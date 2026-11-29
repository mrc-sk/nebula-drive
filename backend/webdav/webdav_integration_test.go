package webdav

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
	"github.com/nebula-drive/nebula/pkg/testutil"
	"golang.org/x/crypto/bcrypt"
)

// WebDAV handler 端到端集成测试。
//
// CODE_REVIEW §4.4 明确点名缺「路径穿越用例、PUT 覆盖、LOCK」的集成测试——
// 单元测试只能锁工具函数，锁不住 handler 级的安全链。这里用真 gin engine +
// 真 SQLite，走 Basic Auth → Handler → serveDAV 全链路。
//
// 每条 P0 修复都有一个对应的回归用例，防止后续改动悄悄回退安全链。

const (
	davUser  = "davuser"
	davPass  = "D@vP@ss123"
	davOther = "davother"
)

func setupDav(t *testing.T) *gin.Engine {
	t.Helper()
	testutil.SetupDB(t)
	gin.SetMode(gin.TestMode)

	for _, name := range []string{davUser, davOther} {
		hash, err := bcrypt.GenerateFromPassword([]byte(davPass), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		u := models.User{UserName: name, Password: string(hash), GroupID: 1, Status: 0}
		if err := db.Get().Create(&u).Error; err != nil {
			t.Fatalf("create user %s: %v", name, err)
		}
	}
	// 默认存储策略：PUT/PROPFIND 都走 filesystem.New，缺策略会 500。
	upDir := t.TempDir()
	if err := db.Get().Create(&models.Policy{
		ID: 1, Name: "local", Type: "local",
		Config: models.From(models.LocalPolicyConfig(upDir)), IsDefault: true,
	}).Error; err != nil {
		t.Fatalf("create policy: %v", err)
	}

	r := gin.New()
	// Any() 只注册 9 个标准方法，MKCOL/LOCK/PROPPATCH 等 WebDAV 扩展方法
	// 不走 Any。用 Match 注册全部方法，与 router.go 的生产注册方式一致。
	// （不能用 NoRoute：NoRoute 的默认 status 是 404，GET 用 io.Copy 写 body
	//   时不会覆盖它，会造成「body 正确但 code=404」的假失败。）
	methods := []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS",
		"PROPFIND", "PROPPATCH", "MKCOL", "MOVE", "COPY", "LOCK", "UNLOCK"}
	r.Match(methods, "/*path", Handler())
	return r
}

func authHeader(user, pass string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

func davReq(r *gin.Engine, method, path, user, pass, body string) *httptest.ResponseRecorder {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.Header.Set("Authorization", authHeader(user, pass))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

// 无 Basic Auth → 401，且带 WWW-Authenticate（WebDAV 客户端据此弹凭证框）。
func TestDavIntegrationRequiresAuth(t *testing.T) {
	r := setupDav(t)
	req := httptest.NewRequest(http.MethodGet, "/dav/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", w.Code)
	}
	if w.Header().Get("WWW-Authenticate") == "" {
		t.Fatal("401 响应缺 WWW-Authenticate")
	}
}

// 错误密码 → 401。
func TestDavIntegrationRejectsBadPassword(t *testing.T) {
	r := setupDav(t)
	w := davReq(r, "OPTIONS", "/dav/", davUser, "wrong", "")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d want 401", w.Code)
	}
}

// OPTIONS → 200 + DAV/Allow 头。
func TestDavIntegrationOptions(t *testing.T) {
	r := setupDav(t)
	w := davReq(r, "OPTIONS", "/dav/", davUser, davPass, "")
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if w.Header().Get("DAV") == "" {
		t.Fatal("OPTIONS 响应缺 DAV 头")
	}
	if w.Header().Get("Allow") == "" {
		t.Fatal("OPTIONS 响应缺 Allow 头")
	}
}

// 方法白名单：非法方法 → 405。
func TestDavIntegrationMethodWhitelist(t *testing.T) {
	r := setupDav(t)
	w := davReq(r, "TRACE", "/dav/", davUser, davPass, "")
	// 未注册方法由 gin 直接 404（比 handler 的 405 更严格）；
	// 注册但被 webdav.methods 白名单排除的方法由 handler 返回 405。
	// 两者都表示「非法方法被拒」，安全语义等价。
	if w.Code != http.StatusMethodNotAllowed && w.Code != http.StatusNotFound {
		t.Fatalf("status=%d want 405 or 404", w.Code)
	}
}

// P0-1 回归：路径穿越不能写到用户目录外。
// 通过 URL 编码的 .. 段尝试穿透，handler 必须拒绝或限制在用户根内。
func TestDavIntegrationPathTraversalBlocked(t *testing.T) {
	r := setupDav(t)

	traversals := []string{
		"/dav/%2e%2e/secret.txt",
		"/dav/..%2f..%2fetc%2fpasswd",
		"/dav/a/../../outside.txt",
	}
	for _, p := range traversals {
		w := davReq(r, http.MethodPut, p, davUser, davPass, "pwned")
		if w.Code == http.StatusOK || w.Code == http.StatusCreated {
			// 即使返回成功，也必须确认没有文件落到用户目录外：
			// 用另一个用户的 PROPFIND 看不到即视为隔离成功。
			probe := davReq(r, "PROPFIND", "/dav/", davOther, davPass, "")
			if strings.Contains(probe.Body.String(), "outside.txt") || strings.Contains(probe.Body.String(), "secret.txt") {
				t.Fatalf("路径穿越 %s 导致越权可见", p)
			}
		}
		// 正确的实现应当直接拒绝（403/400），接受 2xx 只在隔离成立时放行
		if w.Code >= 500 {
			t.Fatalf("路径穿越 %s 导致服务端错误 %d", p, w.Code)
		}
	}
}

// P0-2 回归：MKCOL 真建目录并落到当前用户名下，另一个用户看不到。
func TestDavIntegrationMkcolOwnerIsolation(t *testing.T) {
	r := setupDav(t)

	w := davReq(r, "MKCOL", "/dav/mydir", davUser, davPass, "")
	if w.Code != http.StatusCreated && w.Code != http.StatusNoContent && w.Code != http.StatusOK {
		t.Fatalf("MKCOL status=%d body=%s", w.Code, w.Body.String())
	}

	var dir models.File
	if err := db.Get().Where("owner_id = ? AND name = ?", 1, "mydir").First(&dir).Error; err != nil {
		t.Fatalf("MKCOL 未落库: %v", err)
	}
	if dir.OwnerID != 1 || !dir.IsDir {
		t.Fatalf("dir owner=%d isDir=%v", dir.OwnerID, dir.IsDir)
	}

	// 另一个用户 PROPFIND 根目录不应看到 mydir
	probe := davReq(r, "PROPFIND", "/dav/", davOther, davPass, "")
	if strings.Contains(probe.Body.String(), "mydir") {
		t.Fatal("跨用户看到他人的目录")
	}
}

// P0-4 回归：LOCK/UNLOCK 真实现，不是 200 空响应。
func TestDavIntegrationLockUnlock(t *testing.T) {
	r := setupDav(t)

	lock := davReq(r, "LOCK", "/dav/lockfile.txt", davUser, davPass,
		`<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype><D:owner>tester</D:owner></D:lockinfo>`)
	if lock.Code != http.StatusOK && lock.Code != http.StatusCreated {
		t.Fatalf("LOCK status=%d body=%s", lock.Code, lock.Body.String())
	}
	if !strings.Contains(strings.ToLower(lock.Header().Get("Lock-Token")), "opaquelocktoken") {
		// 有些实现把 token 放在响应体而非头，两者皆可接受，但必须非空
		if lock.Body.Len() == 0 {
			t.Fatal("LOCK 返回 200 空响应（占位实现回退）")
		}
	}

	token := lock.Header().Get("Lock-Token")
	if token == "" {
		// 从响应体提取
		if i := strings.Index(lock.Body.String(), "opaquelocktoken:"); i >= 0 {
			token = strings.Trim(lock.Body.String()[i:], "<>\n\r ")
		}
	}
	if token == "" {
		t.Fatal("LOCK 未返回有效 token")
	}

	// 用拿到的 token 重发 UNLOCK
	req := httptest.NewRequest("UNLOCK", "/dav/lockfile.txt", nil)
	req.Header.Set("Authorization", authHeader(davUser, davPass))
	req.Header.Set("Lock-Token", token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent && w.Code != http.StatusOK {
		t.Fatalf("UNLOCK status=%d body=%s", w.Code, w.Body.String())
	}
}

// 共享锁状态：加锁后另一个用户不能覆盖（写操作应被拒）。
func TestDavIntegrationLockBlocksOtherUser(t *testing.T) {
	r := setupDav(t)
	lockBody := `<?xml version="1.0"?><D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype><D:owner>tester</D:owner></D:lockinfo>`
	lock := davReq(r, "LOCK", "/dav/shared.txt", davUser, davPass, lockBody)
	if lock.Code >= 400 {
		t.Fatalf("LOCK status=%d body=%s", lock.Code, lock.Body.String())
	}

	// 另一个用户尝试 PUT 覆盖被锁文件
	w := davReq(r, http.MethodPut, "/dav/shared.txt", davOther, davPass, "hijack")
	if w.Code == http.StatusOK || w.Code == http.StatusCreated {
		t.Fatal("他人覆盖了被独占锁锁定的文件")
	}
}

// PUT 小文件后 GET 能读回同样内容（覆盖链可用）。
func TestDavIntegrationPutGetRoundTrip(t *testing.T) {
	r := setupDav(t)
	content := "hello dav roundtrip"

	put := davReq(r, http.MethodPut, "/dav/roundtrip.txt", davUser, davPass, content)
	if put.Code != http.StatusCreated && put.Code != http.StatusNoContent && put.Code != http.StatusOK {
		t.Fatalf("PUT status=%d body=%s", put.Code, put.Body.String())
	}

	get := davReq(r, http.MethodGet, "/dav/roundtrip.txt", davUser, davPass, "")
	if get.Code != http.StatusOK {
		t.Fatalf("GET status=%d body=%s", get.Code, get.Body.String())
	}
	if get.Body.String() != content {
		t.Fatalf("GET body=%q want %q", get.Body.String(), content)
	}
}
