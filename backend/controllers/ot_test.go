package controllers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nebula-drive/nebula/internal/cryptox"
	"github.com/nebula-drive/nebula/middleware"
	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
	"github.com/nebula-drive/nebula/pkg/testutil"
)

// TestOTCRUD 覆盖 OT 令牌生命周期：创建（返回明文一次）→ 列表（不含明文）→ 撤销。
func TestOTCRUD(t *testing.T) {
	testutil.SetupDB(t)
	u := makeUser(t, "otuser", false)
	r := userRouter(u)
	r.POST("/ot/create", CreateOT)
	r.GET("/ot", ListOTs)
	r.DELETE("/ot/:id", RevokeOT)

	// 创建：带 scopes 数组（VSIX 侧发这种）
	w := doJSON(r, http.MethodPost, "/ot/create", map[string]any{
		"name":   "VS Studio",
		"scopes": []string{"files:read", "images:stream"},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", w.Code, w.Body.String())
	}
	if !contains(w.Body.String(), "ot_") {
		t.Fatalf("token not returned: %s", w.Body.String())
	}
	var created struct {
		Data struct {
			ID       uint     `json:"id"`
			Token    string   `json:"token"`
			Prefix   string   `json:"prefix"`
			Scopes   []string `json:"scopes"`
			Endpoint string   `json:"endpoint"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(created.Data.Token, otTokenPrefix) {
		t.Fatalf("token prefix wrong: %s", created.Data.Token)
	}
	if len(created.Data.Scopes) != 2 {
		t.Fatalf("scopes = %v", created.Data.Scopes)
	}
	if !strings.HasPrefix(created.Data.Endpoint, "/ot/"+otTokenPrefix) {
		t.Fatalf("endpoint = %s", created.Data.Endpoint)
	}

	// 库中只存哈希，不存明文
	var ot models.OTToken
	if err := db.Get().First(&ot, created.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	if ot.Token == created.Data.Token {
		t.Fatal("明文 token 被写进了库")
	}
	if ot.Token != cryptox.TokenHash(created.Data.Token) {
		t.Fatal("哈希不匹配")
	}

	// 列表不泄露完整 token
	w2 := doJSON(r, http.MethodGet, "/ot", nil)
	if w2.Code != http.StatusOK || strings.Contains(w2.Body.String(), created.Data.Token) {
		t.Fatalf("list leaked token or failed: %d %s", w2.Code, w2.Body.String())
	}

	// 撤销
	w3 := doJSON(r, http.MethodDelete, "/ot/"+itoa(ot.ID), nil)
	if w3.Code != http.StatusOK {
		t.Fatalf("revoke status=%d body=%s", w3.Code, w3.Body.String())
	}
	var after models.OTToken
	db.Get().First(&after, ot.ID)
	if !after.Revoked {
		t.Fatal("revoked 未置位")
	}
}

// TestOTCreateRejectsBadScope 校验 scope 白名单，防止提权。
func TestOTCreateRejectsBadScope(t *testing.T) {
	testutil.SetupDB(t)
	u := makeUser(t, "otbadscope", false)
	r := userRouter(u)
	r.POST("/ot/create", CreateOT)

	w := doJSON(r, http.MethodPost, "/ot/create", map[string]any{
		"name":   "evil",
		"scopes": []string{"admin:all"},
	})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400, body=%s", w.Code, w.Body.String())
	}

	// 空 name 也要拒绝
	w2 := doJSON(r, http.MethodPost, "/ot/create", map[string]any{"scopes": []string{"files:read"}})
	if w2.Code != http.StatusBadRequest {
		t.Fatalf("empty name status=%d", w2.Code)
	}
}

// TestOTGatewayAuth 覆盖 OT 网关鉴权：路径 token / 头 / query 三种传递，
// 以及无 token、撤销、过期、scope 拦截。
func TestOTGatewayAuth(t *testing.T) {
	testutil.SetupDB(t)
	u := makeUser(t, "otgw", false)

	full := otTokenPrefix + "0123456789abcdef0123456789abcdef"
	ot := models.OTToken{
		UserID: u.ID,
		Name:   "gw",
		Token:  cryptox.TokenHash(full),
		Prefix: full[:12] + "****",
		Scopes: "files:read",
	}
	if err := db.Get().Create(&ot).Error; err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	gw := r.Group("/ot/:token", middleware.OTAuth())
	gw.GET("/health", OTHealth)
	gw.GET("/files", OTFiles)

	// 1. 路径 token 有效
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ot/"+full+"/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("path token status=%d body=%s", w.Code, w.Body.String())
	}

	// 2. 头传递（路径占位随便填，头优先）
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/ot/whatever/health", nil)
	req2.Header.Set("X-Nebula-OT", full)
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("header token status=%d body=%s", w2.Code, w2.Body.String())
	}

	// 3. query 传递
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, httptest.NewRequest(http.MethodGet, "/ot/whatever/health?ot="+full, nil))
	if w3.Code != http.StatusOK {
		t.Fatalf("query token status=%d body=%s", w3.Code, w3.Body.String())
	}

	// 4. 无 token → 401
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, httptest.NewRequest(http.MethodGet, "/ot//health", nil))
	if w4.Code != http.StatusUnauthorized {
		t.Fatalf("no token status=%d want 401", w4.Code)
	}

	// 5. scope 不足 → 403（只有 files:read，不该过 images:read 的网关）
	w5 := httptest.NewRecorder()
	r.GET("/ot/:token/image/:id", middleware.OTAuth(), func(c *gin.Context) {
		if !middleware.OTHasScope(middleware.CurrentOT(c), "images:read") {
			c.JSON(http.StatusForbidden, gin.H{"code": 403})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": 0})
	})
	r.ServeHTTP(w5, httptest.NewRequest(http.MethodGet, "/ot/"+full+"/image/1", nil))
	if w5.Code != http.StatusForbidden {
		t.Fatalf("scope check status=%d want 403", w5.Code)
	}

	// 6. 撤销后 → 401
	db.Get().Model(&models.OTToken{}).Where("id = ?", ot.ID).Update("revoked", true)
	w6 := httptest.NewRecorder()
	r.ServeHTTP(w6, httptest.NewRequest(http.MethodGet, "/ot/"+full+"/health", nil))
	if w6.Code != http.StatusUnauthorized || !strings.Contains(w6.Body.String(), "revoked") {
		t.Fatalf("revoked status=%d body=%s", w6.Code, w6.Body.String())
	}

	// 7. 过期 → 401
	db.Get().Model(&models.OTToken{}).Where("id = ?", ot.ID).Updates(map[string]any{
		"revoked": false, "expires_at": time.Now().Add(-time.Hour),
	})
	w7 := httptest.NewRecorder()
	r.ServeHTTP(w7, httptest.NewRequest(http.MethodGet, "/ot/"+full+"/health", nil))
	if w7.Code != http.StatusUnauthorized || !strings.Contains(w7.Body.String(), "expired") {
		t.Fatalf("expired status=%d body=%s", w7.Code, w7.Body.String())
	}
}
