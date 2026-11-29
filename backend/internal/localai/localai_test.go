package localai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
	"github.com/nebula-drive/nebula/pkg/testutil"
)

func TestDisclaimerGate(t *testing.T) {
	testutil.SetupDB(t)
	if IsAccepted() {
		t.Fatal("初始状态不应已同意")
	}
	if err := Enable(); err == nil || !strings.Contains(err.Error(), "免责声明") {
		t.Fatalf("未同意时 Enable 应拒绝，got %v", err)
	}
	if err := Accept("admin"); err != nil {
		t.Fatal(err)
	}
	if !IsAccepted() {
		t.Fatal("Accept 后应已同意")
	}
	st := GetStatus()
	if !st.Accepted || st.Phase != "idle" {
		t.Fatalf("status = %+v", st)
	}
	if !strings.Contains(Disclaimer(), "300") && !strings.Contains(Disclaimer(), "第三方") {
		t.Fatal("免责声明内容缺失")
	}
}

func TestDownloadFirstFallback(t *testing.T) {
	testutil.SetupDB(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/good":
			_, _ = w.Write([]byte("hello model"))
		case "/bad":
			http.Error(w, "nope", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "model.gguf")

	// 第一个 URL 失败，第二个成功 —— 验证多源回退
	got, err := downloadFirst(context.Background(),
		[]string{srv.URL + "/bad", srv.URL + "/good"}, dest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(got)
	if err != nil || string(data) != "hello model" {
		t.Fatalf("data=%q err=%v", data, err)
	}

	// 超限保护
	small := filepath.Join(dir, "small.gguf")
	if err := downloadTo(context.Background(), srv.URL+"/good", small, 3); err == nil {
		t.Fatal("超过上限应失败")
	}
	if _, err := os.Stat(small + ".part"); !os.IsNotExist(err) {
		t.Fatal("超限后应清理 .part 临时文件")
	}
}

func TestStatusSettings(t *testing.T) {
	testutil.SetupDB(t)
	// 模拟下载进度状态写入
	for k, v := range map[string]string{
		KeyPhase: "downloading", KeyProgress: "42", KeyError: "下载中",
		KeyRuntimePath: "data/local-ai/llama-server.exe", KeyModelPath: "data/local-ai/qwen.gguf",
	} {
		var s models.Setting
		if err := db.Get().Where("`key` = ?", k).First(&s).Error; err != nil {
			db.Get().Create(&models.Setting{Key: k, Value: v})
		} else {
			db.Get().Model(&s).Update("value", v)
		}
	}
	st := GetStatus()
	if st.Phase != "downloading" || st.Progress != 42 || st.Error != "下载中" {
		t.Fatalf("status = %+v", st)
	}
	if st.RuntimePath == "" || st.ModelPath == "" || st.Port != LocalPort || st.URL != LocalURL {
		t.Fatalf("status detail = %+v", st)
	}
}
