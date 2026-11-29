// Package localai 实现「AI 免插件一键启用」：
//
// 管理员同意免责声明后，一键下载本地推理运行时 + 小模型，启动 OpenAI 兼容网关，
// 并把网盘 AI 配置自动指向本地端点 —— 全程不需要手填远程 AI 端点。
//
// 状态全部落在 settings KV（ai.local.*），进程重启后可恢复探测；
// 下载源是可配置 URL 列表，管理员可在部署环境替换成内网镜像。
package localai

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
)

// 免责声明版本：内容变更时递增，管理员需重新同意。
const DisclaimerVersion = "1.0"

// 免责声明正文（前端也会展示同一份文本，由 /api/admin/ai/local/disclaimer 提供）。
const DisclaimerText = `启用本地 AI 前请知悉：

1. 本地模型将从公网下载运行时与模型文件（约 300–500 MB），占用磁盘与带宽。
2. 模型文件来自第三方开源社区，本站只提供下载与启动能力，不对模型内容、授权与安全性负责。
3. 本地推理在本机进行，数据不上传云端；但推理结果由模型生成，可能不准确，请勿作为唯一决策依据。
4. 本地网关仅监听 127.0.0.1，不对公网开放；请勿手动改监听地址。
5. 你可随时关闭本地 AI 或删除已下载文件，网盘不会因此丢失数据。`

// settings key
const (
	KeyAccepted    = "ai.local.disclaimer_accepted" // "v1.0|2026-...|admin"
	KeyPhase       = "ai.local.phase"               // idle|downloading|starting|running|failed
	KeyProgress    = "ai.local.progress"            // 0-100
	KeyError       = "ai.local.error"
	KeyRuntimePath = "ai.local.runtime_path"
	KeyModelPath   = "ai.local.model_path"
	KeyStartedAt   = "ai.local.started_at"
)

// 默认下载源。管理员可通过 settings 覆盖为内网镜像。
// 运行时用 llama.cpp 官方单文件二进制（llama-server），OpenAI 兼容，无需 Python 依赖。
var (
	DefaultRuntimeURLs = []string{
		"https://github.com/ggml-org/llama.cpp/releases/download/b4688/llama-b4688-bin-win-cpu-x64.zip",
	}
	DefaultModelURLs = []string{
		"https://huggingface.co/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q4_k_m.gguf",
		"https://hf-mirror.com/Qwen/Qwen2.5-0.5B-Instruct-GGUF/resolve/main/qwen2.5-0.5b-instruct-q4_k_m.gguf",
	}
)

const (
	LocalPort  = 8083
	LocalModel = "qwen2.5-0.5b-instruct"
	LocalURL   = "http://127.0.0.1:8083/v1"
)

// Status 是前端轮询拿到的状态快照。
type Status struct {
	Phase       string `json:"phase"`
	Progress    int    `json:"progress"`
	Error       string `json:"error,omitempty"`
	Accepted    bool   `json:"accepted"`
	Disclaimer  string `json:"disclaimer,omitempty"`
	RuntimePath string `json:"runtimePath,omitempty"`
	ModelPath   string `json:"modelPath,omitempty"`
	Running     bool   `json:"running"`
	Port        int    `json:"port"`
	Model       string `json:"model"`
	URL         string `json:"url"`
}

var (
	mu        sync.Mutex
	proc      *exec.Cmd
	cancelRun context.CancelFunc
)

func setting(key string) string {
	var s models.Setting
	if err := db.Get().Where("`key` = ?", key).First(&s).Error; err != nil {
		return ""
	}
	return s.Value
}

func setSetting(key, value string) {
	var s models.Setting
	if err := db.Get().Where("`key` = ?", key).First(&s).Error; err != nil {
		db.Get().Create(&models.Setting{Key: key, Value: value})
		return
	}
	db.Get().Model(&s).Update("value", value)
}

// GetStatus 读当前状态；running 字段额外做一次真实健康检查。
func GetStatus() Status {
	st := Status{
		Phase:       setting(KeyPhase),
		Progress:    atoi(setting(KeyProgress)),
		Error:       setting(KeyError),
		RuntimePath: setting(KeyRuntimePath),
		ModelPath:   setting(KeyModelPath),
		Port:        LocalPort,
		Model:       LocalModel,
		URL:         LocalURL,
	}
	if st.Phase == "" {
		st.Phase = "idle"
	}
	acc := setting(KeyAccepted)
	st.Accepted = strings.HasPrefix(acc, "v"+DisclaimerVersion+"|")
	st.Running = healthy()
	return st
}

// Disclaimer 返回免责声明文本。
func Disclaimer() string { return DisclaimerText }

// Accept 记录管理员同意。必须显式调用，下载接口会校验。
func Accept(admin string) error {
	if strings.TrimSpace(admin) == "" {
		admin = "admin"
	}
	setSetting(KeyAccepted, fmt.Sprintf("v%s|%s|%s", DisclaimerVersion, time.Now().Format(time.RFC3339), admin))
	setSetting(KeyPhase, "idle")
	setSetting(KeyError, "")
	return nil
}

// IsAccepted 是否已同意当前版本的免责声明。
func IsAccepted() bool {
	return strings.HasPrefix(setting(KeyAccepted), "v"+DisclaimerVersion+"|")
}

// dataDir 返回本地 AI 的存放目录（网盘 data/local-ai）。
func dataDir() (string, error) {
	// conf.DataDir 在启动时已设置；这里用 settings 里的上传路径推导更稳。
	// 直接放到工作目录下的 data/local-ai，与后端数据目录一致。
	p := filepath.Join("data", "local-ai")
	if err := os.MkdirAll(p, 0o755); err != nil {
		return "", err
	}
	return p, nil
}

// Enable 一键启用：下载运行时与模型 → 启动网关 → 健康检查。
// 返回 error 只表示「启动流程本身没能开始」，详细进度从 Status 轮询。
func Enable() error {
	mu.Lock()
	defer mu.Unlock()

	if !IsAccepted() {
		return errors.New("必须先同意免责声明")
	}
	if phase := setting(KeyPhase); phase == "downloading" || phase == "starting" {
		return errors.New("本地 AI 正在启动中，请稍候")
	}
	if healthy() {
		setSetting(KeyPhase, "running")
		return nil
	}

	setSetting(KeyPhase, "downloading")
	setSetting(KeyProgress, "0")
	setSetting(KeyError, "")

	ctx, cancel := context.WithCancel(context.Background())
	cancelRun = cancel
	go runEnable(ctx)
	return nil
}

// Disable 停止网关并清理运行状态（不删文件，方便下次快速恢复）。
func Disable() error {
	mu.Lock()
	defer mu.Unlock()
	if cancelRun != nil {
		cancelRun()
		cancelRun = nil
	}
	if proc != nil && proc.Process != nil {
		_ = proc.Process.Kill()
		proc = nil
	}
	setSetting(KeyPhase, "idle")
	setSetting(KeyProgress, "0")
	return nil
}

// Cancel 取消正在进行的下载/启动。
func Cancel() error { return Disable() }

func runEnable(ctx context.Context) {
	dir, err := dataDir()
	if err != nil {
		fail(err.Error())
		return
	}

	runtimePath := setting(KeyRuntimePath)
	if runtimePath == "" || !fileExists(runtimePath) {
		urls := runtimeURLs()
		settingMsg("正在下载本地推理运行时…")
		runtimePath, err = downloadFirst(ctx, urls, filepath.Join(dir, "runtime.zip"), 60<<20)
		if err != nil {
			fail("下载运行时失败：" + err.Error())
			return
		}
		// llama.cpp 发行包是 zip；解压出 llama-server.exe
		exe, err := unzipFind(runtimePath, dir, "llama-server")
		if err != nil {
			fail("解压运行时失败：" + err.Error())
			return
		}
		runtimePath = exe
		setSetting(KeyRuntimePath, runtimePath)
	}
	setProgress(30)

	modelPath := setting(KeyModelPath)
	if modelPath == "" || !fileExists(modelPath) {
		urls := modelURLs()
		settingMsg("正在下载本地模型（约 300 MB）…")
		modelPath, err = downloadFirst(ctx, urls, filepath.Join(dir, LocalModel+".gguf"), 800<<20)
		if err != nil {
			fail("下载模型失败：" + err.Error())
			return
		}
		setSetting(KeyModelPath, modelPath)
	}
	setProgress(80)

	setSetting(KeyPhase, "starting")
	settingMsg("正在启动本地网关…")
	if err := startGateway(ctx, runtimePath, modelPath); err != nil {
		fail("启动网关失败：" + err.Error())
		return
	}
	setProgress(100)
	setSetting(KeyPhase, "running")
	setSetting(KeyError, "")
}

func settingMsg(msg string) { setSetting(KeyError, msg) } // 复用 error 字段承载进度文案；进度到 100 会清空

func fail(msg string) {
	setSetting(KeyPhase, "failed")
	setSetting(KeyError, msg)
}

func setProgress(p int) { setSetting(KeyProgress, strconv.Itoa(p)) }

func startGateway(ctx context.Context, exe, model string) error {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(exe), ".exe") {
		exe += ".exe"
	}
	cmd := exec.CommandContext(ctx, exe,
		"-m", model,
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(LocalPort),
		"--alias", LocalModel,
	)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	mu.Lock()
	proc = cmd
	mu.Unlock()

	// 等健康检查通过（最多 60 秒）
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if healthy() {
			setSetting(KeyStartedAt, time.Now().Format(time.RFC3339))
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("网关 60 秒内未就绪，请检查运行时是否可执行")
}

// healthy 检查本地 OpenAI 兼容网关是否活着。
func healthy() bool {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/v1/models", LocalPort))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func runtimeURLs() []string {
	if s := setting("ai.local.runtime_urls"); s != "" {
		return splitURLs(s)
	}
	return DefaultRuntimeURLs
}

func modelURLs() []string {
	if s := setting("ai.local.model_urls"); s != "" {
		return splitURLs(s)
	}
	return DefaultModelURLs
}

func splitURLs(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// downloadFirst 依次尝试多个 URL，第一个成功的写入 dest 并返回路径。
func downloadFirst(ctx context.Context, urls []string, dest string, maxBytes int64) (string, error) {
	var lastErr error
	for _, u := range urls {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err := downloadTo(ctx, u, dest, maxBytes); err != nil {
			lastErr = err
			continue
		}
		return dest, nil
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的下载地址")
	}
	return "", lastErr
}

func downloadTo(ctx context.Context, url, dest string, maxBytes int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "NebulaDrive-LocalAI/1.0")
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	var written int64
	buf := make([]byte, 256<<10)
	lastReport := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > maxBytes {
				f.Close()
				os.Remove(tmp)
				return fmt.Errorf("文件超过 %d MB 上限", maxBytes>>20)
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return werr
			}
			if time.Since(lastReport) > 500*time.Millisecond && total > 0 {
				setProgress(20 + int(50*written/total))
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// unzipFind 从 zip 中找出名字包含 want 的第一个文件，解压到 dir 并返回路径。
func unzipFind(zipPath, dir, want string) (string, error) {
	// 复用标准库 archive/zip
	r, err := openZip(zipPath)
	if err != nil {
		return "", err
	}
	defer r.Close()
	for _, f := range r.File {
		base := filepath.Base(f.Name)
		if !strings.Contains(strings.ToLower(base), want) {
			continue
		}
		if f.FileInfo().IsDir() {
			continue
		}
		target := filepath.Join(dir, filepath.Base(f.Name))
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			rc.Close()
			return "", err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return "", err
		}
		return target, nil
	}
	return "", fmt.Errorf("zip 中未找到 %s", want)
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() > 0
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// openZip 打开 zip 归档。单独成函数便于测试替换。
func openZip(path string) (*zip.ReadCloser, error) { return zip.OpenReader(path) }
