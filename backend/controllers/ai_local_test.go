package controllers

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nebula-drive/nebula/internal/ai"
	"github.com/nebula-drive/nebula/internal/localai"
	"github.com/nebula-drive/nebula/pkg/testutil"
)

// TestAILocalDisclaimerGate 验证必须先同意免责声明才能一键启用。
func TestAILocalDisclaimerGate(t *testing.T) {
	testutil.SetupDB(t)
	u := makeUser(t, "ailocaladmin", true)
	r := userRouter(u)
	r.GET("/ai/local/disclaimer", AILocalDisclaimer)
	r.POST("/ai/local/enable", AILocalEnable)

	// 免责声明可读
	w := doJSON(r, http.MethodGet, "/ai/local/disclaimer", nil)
	// 响应里的中文被 JSON 转义，检查 version 字段即可确认返回了声明
	if w.Code != http.StatusOK || !contains(w.Body.String(), `"version":"1.0"`) {
		t.Fatalf("disclaimer status=%d body=%s", w.Code, w.Body.String())
	}

	// 未同意 → 403
	w2 := doJSON(r, http.MethodPost, "/ai/local/enable", map[string]any{})
	if w2.Code != http.StatusForbidden || !strings.Contains(w2.Body.String(), "免责声明") {
		t.Fatalf("enable before accept status=%d body=%s", w2.Code, w2.Body.String())
	}

	// 同意 → 可进入启动流程
	if err := localai.Accept(u.UserName); err != nil {
		t.Fatal(err)
	}
	w3 := doJSON(r, http.MethodPost, "/ai/local/enable", map[string]any{})
	if w3.Code != http.StatusOK {
		t.Fatalf("enable after accept status=%d body=%s", w3.Code, w3.Body.String())
	}
	// 及时取消后台下载 goroutine，避免测试进程残留
	_ = localai.Disable()

	// 一键启用后 AI 配置应自动指向本地网关（无需手填端点）
	cfg := ai.LoadConfig()
	if !cfg.Enabled || cfg.BaseURL != localai.LocalURL || cfg.Model != localai.LocalModel {
		t.Fatalf("config = enabled:%v baseURL:%s model:%s", cfg.Enabled, cfg.BaseURL, cfg.Model)
	}
}
