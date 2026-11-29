package routers

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/nebula-drive/nebula/conf"
	"github.com/nebula-drive/nebula/controllers"
	"github.com/nebula-drive/nebula/internal/pluginhttp"
	"github.com/nebula-drive/nebula/middleware"
	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
	"github.com/nebula-drive/nebula/webdav"
)

// corsOriginCache 缓存从 settings 读到的额外允许来源，避免每个请求查库。
var (
	corsOriginCache   []string
	corsOriginCacheAt time.Time
	corsOriginMutex   sync.RWMutex
)

// extraAllowedOrigins 读取 settings: cors.allowed_origins（逗号或换行分隔）。
// 缺省为空 —— 只允许同源与本机开发来源，绝不放开为 *。
func extraAllowedOrigins() []string {
	corsOriginMutex.RLock()
	if time.Since(corsOriginCacheAt) < time.Minute {
		out := corsOriginCache
		corsOriginMutex.RUnlock()
		return out
	}
	corsOriginMutex.RUnlock()

	var list []string
	if d := db.Get(); d != nil {
		var s models.Setting
		if err := d.Where("`key` = ?", "cors.allowed_origins").First(&s).Error; err == nil && s.Value != "" {
			for _, part := range strings.FieldsFunc(s.Value, func(r rune) bool {
				return r == ',' || r == '\n' || r == ';' || r == ' '
			}) {
				part = strings.TrimSpace(part)
				if part != "" {
					list = append(list, part)
				}
			}
		}
	}
	corsOriginMutex.Lock()
	corsOriginCache = list
	corsOriginCacheAt = time.Now()
	corsOriginMutex.Unlock()
	return list
}

// allowedOrigin 决定是否放行请求的 Origin。
//   - 同源（Host 与 Origin 主机一致）：放行
//   - 本机开发来源（localhost / 127.0.0.1 / [::1] 任意端口）：放行
//   - settings 中显式配置的来源：放行
//   - 其余：拒绝
func allowedOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if isLoopbackHost(host) {
		return true
	}
	for _, allow := range extraAllowedOrigins() {
		if strings.EqualFold(strings.TrimSuffix(allow, "/"), strings.TrimSuffix(origin, "/")) {
			return true
		}
	}
	// 同源判断交给浏览器：这里无法拿到当前请求 Host，因此同源由前端相对路径天然满足，
	// 不依赖 CORS 头。跨源请求必须显式列入白名单。
	return false
}

// isLoopbackHost 判断是否为本机主机名
func isLoopbackHost(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1", "[::1]":
		return true
	}
	return strings.HasSuffix(host, ".localhost")
}

// davAllMethods Gin r.Any 只覆盖 9 个 HTTP 方法，不含 WebDAV 扩展方法（PROPFIND/MKCOL/MOVE/COPY/LOCK/UNLOCK/PROPPATCH）。
// 这里显式列出所有方法，确保 WebDAV 客户端（Windows/Finder/RaiDrive）能真实挂载。
var davAllMethods = []string{
	"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS",
	"PROPFIND", "PROPPATCH", "MKCOL", "MOVE", "COPY", "LOCK", "UNLOCK",
}

// CORS 相关变量见下方 corsOriginCache / allowedOrigin

func Setup() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.GzipMiddleware())
	// CORS（对应 CODE_REVIEW P0-5）：
	//   原实现 AllowAllOrigins + AllowHeaders:* 让任意站点都能带 Cookie 调用本服务 API，
	//   配合 AllowCredentials 一旦被打开即为完整的 CSRF/凭证窃取面。
	//   这里改为白名单：同源 + settings 里显式配置的额外来源；未配置时仅允许本机来源。
	r.Use(cors.New(cors.Config{
		AllowOriginFunc:  allowedOrigin,
		AllowMethods:     append([]string{}, davAllMethods...),
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "X-Requested-With", "X-CSRF-Token", "Range"},
		ExposeHeaders:    []string{"Content-Length", "Content-Range", "Accept-Ranges", "Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	r.Use(middleware.IPGuard())
	r.Use(middleware.InstallGuard())
	r.Use(middleware.StaticCache())

	r.GET("/api/health", controllers.HealthCheck)

	api := r.Group("/api")
	// v2 请求边界钩子：覆盖全部 /api 请求（含 /api/health 之外的所有路由）。
	api.Use(middleware.PluginRequestHooks())
	{
		api.GET("/install/status", controllers.InstallStatus)
		inst := api.Group("", middleware.InstalledBlock())
		{
			inst.POST("/install", controllers.Install)
			inst.POST("/install/test-db", controllers.TestDB)
		}

		auth := api.Group("/auth")
		{
			auth.POST("/login", middleware.RateLimit("login"), controllers.Login)
			auth.POST("/register", controllers.Register)
			auth.GET("/register-mode", controllers.RegisterMode)
		}
		authAuthed := api.Group("/auth", middleware.Auth(true))
		{
			authAuthed.POST("/logout", controllers.Logout)
			authAuthed.GET("/me", controllers.Me)
			authAuthed.POST("/2fa/setup", controllers.Setup2FA)
			authAuthed.POST("/2fa/confirm", controllers.Confirm2FA)
			authAuthed.PUT("/password", controllers.ChangePassword)
			authAuthed.PUT("/profile", controllers.UpdateProfile)
		}

		admin := api.Group("/admin", middleware.Auth(true), middleware.AdminOnly())
		{
			admin.GET("/users", controllers.ListUsers)
			admin.POST("/users", controllers.CreateUser)
			admin.PUT("/users/:id", controllers.UpdateUser)
			admin.DELETE("/users/:id", middleware.RequireConfirm(), controllers.DeleteUser)
			admin.GET("/groups", controllers.ListGroups)
			admin.POST("/groups", controllers.CreateGroup)
			admin.PUT("/groups/:id", controllers.UpdateGroup)
			// 插件：安装/启停/卸载/日志/钩子清单/商店
			//
			// 启停是热加载（拉起或杀掉子进程），不重启主服务。
			// 卸载与安装需要 RequireConfirm —— 它们会删目录、跑第三方代码。
			admin.GET("/plugins", controllers.ListPlugins)
			admin.GET("/plugins/hooks", controllers.ListPluginHooks)
			admin.GET("/plugins/hooks/all", controllers.ListAllPluginPoints) // 803 个扩展点（制作器用）
			admin.GET("/plugins/store", controllers.StorePluginCatalog)
			admin.GET("/plugins/agreement", controllers.GetPluginAgreement)
			admin.POST("/plugins/agreement", controllers.AcceptPluginAgreement)
			admin.GET("/plugins/logs", controllers.PluginLogs)
			admin.POST("/plugins/install", controllers.InstallPlugin)
			admin.POST("/plugins/:name/uninstall",
				middleware.RequireConfirm(), controllers.UninstallPlugin)
			admin.POST("/plugins/:name/enable", controllers.EnablePlugin)
			admin.POST("/plugins/:name/disable", controllers.DisablePlugin)
			admin.POST("/plugins/:name/restart", controllers.RestartPlugin)
			admin.PUT("/plugins/:name/config", controllers.UpdatePluginConfig)
			// 系统备份 / 恢复（宿主自己生成 zip：SQLite 库 + 文件清单）
			//
			// 前缀用 /system/ 而不是裸 /backup：v2 的注册型 backup 插件
			// 扩展点占了 /api/admin/backup（pluginAdmin 组，语义是
			// "由插件导出数据"）。两者是不同的东西 —— 系统备份是宿主
			// 自己做的事，插件备份是委托插件做，混在一个路径上迟早误调。
			//
			// 恢复挂 RequireConfirm：它会替换整个数据库文件，
			// 需要管理员输入密码二次确认（与卸载插件同一道门槛）。
			admin.POST("/system/backup", controllers.CreateBackup)
			admin.GET("/system/backup/download", controllers.DownloadBackup)
			admin.POST("/system/backup/restore",
				middleware.RequireConfirm(), controllers.RestoreBackup)

			// 插件签名与信任
			//
			// 移除信任不需要 RequireConfirm：它是可逆的（再加回来即可），
			// 而且撤销签名信任往往是应急操作，多一道密码门槛会拖慢处置。
			admin.GET("/plugins/trust", controllers.GetPluginTrust)
			admin.POST("/plugins/trust", controllers.AddPluginTrustKey)
			admin.DELETE("/plugins/trust/:keyId", controllers.RemovePluginTrustKey)
			admin.PUT("/plugins/trust/mode", controllers.SetPluginTrustMode)
			admin.GET("/policies", controllers.ListPolicies)
			admin.POST("/policies", controllers.CreatePolicy)
			admin.PUT("/policies/:id", controllers.UpdatePolicy)
			admin.DELETE("/policies/:id", controllers.DeletePolicy)
			admin.GET("/settings", controllers.GetSettings)
			admin.POST("/settings", controllers.SaveSettings)
			// 前端 api.admin.saveSettings 用的是 PUT；历史上这里只注册了 POST，
			// 导致后台设置保存一律 404。两个方法都保留，避免已有调用方被破坏。
			admin.PUT("/settings", controllers.SaveSettings)
			// 智能时代：AI 网关配置 / 连通性测试 / 用量与日志
			admin.GET("/ai/config", controllers.GetAIConfig)
			admin.POST("/ai/config", controllers.SaveAIConfig)
			admin.POST("/ai/test", controllers.TestAIConfig)
			admin.GET("/ai/usage", controllers.AIUsage)
			admin.GET("/ai/logs", controllers.AILogs)
			// AI 免插件一键启用（本地模型）：免责声明 → 下载 → 启动 → 自动配置
			admin.GET("/ai/local/disclaimer", controllers.AILocalDisclaimer)
			admin.GET("/ai/local/status", controllers.AILocalStatus)
			admin.POST("/ai/local/accept", controllers.AILocalAccept)
			admin.POST("/ai/local/enable", controllers.AILocalEnable)
			admin.POST("/ai/local/stop", controllers.AILocalStop)
			admin.GET("/dashboard", controllers.Dashboard)
			admin.POST("/upload-cert", controllers.UploadCert)
			admin.GET("/ip-bans", controllers.ListIPBans)
			admin.POST("/ip-bans", controllers.AddIPBan)
			admin.DELETE("/ip-bans/:id", controllers.DeleteIPBan)
			// 付费体系
			admin.GET("/plans", controllers.ListPlans)
			admin.POST("/plans", controllers.CreatePlan)
			admin.PUT("/plans/:id", controllers.UpdatePlan)
			admin.DELETE("/plans/:id", controllers.DeletePlan)
			admin.GET("/codes", controllers.ListCodes)
			admin.POST("/codes/generate", controllers.GenerateCodes)
			admin.PUT("/codes/:id/disable", controllers.DisableCode)
			admin.DELETE("/codes/:id", controllers.DeleteCode)
			admin.GET("/subscriptions", controllers.ListSubscriptions)
			admin.GET("/redemption-logs", controllers.ListRedemptionLogs)
		}

		files := api.Group("/files", middleware.Auth(true))
		{
			files.GET("", controllers.List)
			files.GET("/search", controllers.Search)
			files.GET("/tags", controllers.ListTags)
			files.PUT("/tags", controllers.UpdateTag)
			files.POST("/batch-move", controllers.BatchMove)
			files.POST("/batch-copy", controllers.BatchCopy)
			files.POST("/batch-policy", controllers.BatchPolicy)
			files.POST("/batch-delete", middleware.RequireConfirm(), controllers.BatchDelete)
			files.POST("/batch-rename", controllers.BatchRename)
			files.POST("/batch-tag", controllers.BatchAddTag)
			files.GET("/search-history", controllers.ListSearchHistory)
			files.POST("/search-history", controllers.SaveSearchHistory)
			files.DELETE("/search-history", controllers.ClearSearchHistory)
			// 智能推荐 / 近期常用 / 热门 / 隐私清理
			files.GET("/suggest", controllers.SuggestFiles)
			files.GET("/recent", controllers.RecentFiles)
			files.GET("/hot", controllers.HotFiles)
			files.DELETE("/access", controllers.ClearMyAccess)
			files.GET("/breadcrumb/:id", controllers.Breadcrumb)
			files.POST("/mkdir", controllers.Mkdir)
			files.POST("/rapid", controllers.Rapid)
			files.POST("/upload", middleware.RateLimit("upload"), controllers.Upload)
			files.POST("/chunk-init", middleware.RateLimit("upload"), controllers.ChunkInit)
			files.POST("/chunk-upload", middleware.RateLimit("upload"), controllers.ChunkUpload)
			files.POST("/chunk-merge", middleware.RateLimit("upload"), controllers.ChunkMerge)
			files.GET("/:id/download", controllers.Download)
			files.PUT("/:id/rename", controllers.Rename)
			files.PUT("/:id/move", controllers.Move)
			files.DELETE("/:id", middleware.RequireConfirm(), controllers.Delete)
			files.POST("/:id/restore", controllers.Restore)
			files.POST("/:id/purge", controllers.Purge)
			files.GET("/:id/preview", controllers.Preview)
			files.GET("/:id/thumb", controllers.Thumb)
			// 文件版本控制
			files.POST("/:id/upload-version", controllers.UploadVersion)
			files.GET("/:id/versions", controllers.ListVersions)
			files.GET("/:id/versions/:vid/download", controllers.DownloadVersion)
			files.POST("/:id/versions/:vid/restore", controllers.RestoreVersion)
			files.DELETE("/:id/versions/:vid", controllers.DeleteVersion)
			// 文件标签
			files.POST("/:id/tags", controllers.AddTag)
			files.DELETE("/:id/tags/:tag", controllers.RemoveTag)
			files.GET("/:id/tags", controllers.ListFileTags)
			// 协作编辑
			files.GET("/:id/collab", controllers.CollabOpen)
			files.POST("/:id/collab/save", controllers.CollabSave)
			// 代码空间（后台开关默认关，关闭时接口 404）
			files.GET("/:id/content", controllers.GetFileContent)
			files.PUT("/:id/content", controllers.SaveFileContent)
		}

		// 智能时代：AI 场景（登录即可用；未配模型时自动降级为本地算法）
		aiGroup := api.Group("/ai", middleware.Auth(true))
		{
			aiGroup.GET("/status", controllers.AIStatus)
			aiGroup.POST("/search", controllers.AISearch)
			aiGroup.POST("/ask", controllers.AIAsk)
			aiGroup.POST("/complete", controllers.AIComplete)
			aiGroup.POST("/summary/:id", controllers.AISummaryFile)
		}

		// Yjs CRDT 同步 WebSocket
		api.GET("/collab/ws/:docId", middleware.Auth(true), controllers.CollabWS)

		shares := api.Group("/shares", middleware.Auth(true))
		{
			shares.GET("", controllers.ListShares)
			shares.POST("", controllers.CreateShare)
			shares.DELETE("/:id", controllers.DeleteShare)
		}
		// 公开分享页读取：既支持前端 GET query 参数，也兼容前端 POST body（password/extractCode）
		api.GET("/shares/:id", controllers.GetShare)
		api.POST("/shares/:id", controllers.GetShare)
		// 公开分享下载/预览。必须挂在 api 上（无 Auth 中间件）——
		// 分享的接收方通常没登录，这是分享功能能成立的唯一途径。
		// 权限由控制器内的密码/提取码/祖先链校验负责，见 serveShareFile 注释。
		// preview 与 download 分开：前者 inline 且不计下载次数，后者 attachment 且计数。
		api.GET("/shares/:id/download", controllers.DownloadShare)
		api.GET("/shares/:id/preview", controllers.PreviewShare)

		// CDN 回源端点：免登录（CDN 不带 Bearer），靠短时效 HMAC 签名鉴权。
		// 未配置 CDN 时该路由恒 404，不会成为公开文件通道。
		api.GET("/cdn/files/:id", controllers.CDNOrigin)

		tasks := api.Group("/tasks", middleware.Auth(true))
		{
			tasks.GET("", controllers.ListTasks)
			tasks.POST("", controllers.CreateTask)
			tasks.POST("/:id/cancel", controllers.CancelTask)
			tasks.POST("/:id/retry", controllers.RetryTask)
		}

		notifications := api.Group("/notifications", middleware.Auth(true))
		{
			notifications.GET("", controllers.ListNotifications)
			notifications.GET("/unread-count", controllers.UnreadCount)
			notifications.PUT("/:id/read", controllers.MarkRead)
			notifications.PUT("/read-all", controllers.MarkAllRead)
			notifications.DELETE("/:id", controllers.DeleteNotification)
		}

		api.GET("/ws", middleware.Auth(true), controllers.WSHandler)

		// OAuth2.0
		oauth := api.Group("/oauth")
		{
			oauth.POST("/apps", middleware.Auth(true), middleware.AdminOnly(), controllers.CreateOAuthApp)
			oauth.GET("/apps", middleware.Auth(true), controllers.ListOAuthApps)
			oauth.DELETE("/apps/:id", middleware.Auth(true), controllers.DeleteOAuthApp)
			oauth.GET("/authorize", middleware.Auth(true), controllers.OAuthAuthorize)
			oauth.POST("/authorize", middleware.Auth(true), controllers.OAuthAuthorizeConfirm)
			oauth.POST("/token", controllers.OAuthToken)
			oauth.GET("/userinfo", middleware.APIAuth(), controllers.OAuthUserInfo)
		}

		// 个人访问令牌
		pat := api.Group("/pat", middleware.Auth(true))
		{
			pat.POST("", controllers.CreatePAT)
			pat.GET("", controllers.ListPATs)
			pat.DELETE("/:id", controllers.DeletePAT)
		}

		// OT（Open Token）令牌管理 —— autoAuto 端点的简化形态。
		// 需登录：只有令牌所有者能创建/查看/撤销自己的 OT。
		ot := api.Group("/ot", middleware.Auth(true))
		{
			ot.POST("/create", controllers.CreateOT)
			ot.GET("", controllers.ListOTs)
			ot.DELETE("/:id", controllers.RevokeOT)
		}

		// 付费体系（用户端）
		api.GET("/plans", controllers.GetPlans)
		planUser := api.Group("/plan", middleware.Auth(true))
		{
			planUser.GET("/my", controllers.GetMySubscription)
			planUser.POST("/redeem", controllers.RedeemCode)
		}

		// 开放 API v1（OAuth Token / PAT 鉴权）
		v1 := api.Group("/v1", middleware.APIAuth())
		v1.Use(middleware.PluginOpenAPIHooks())
		{
			v1.GET("/files", controllers.List)
			v1.POST("/files/upload", middleware.RateLimit("upload"), controllers.Upload)
			v1.GET("/files/:id/download", controllers.Download)
		}

		// ---- v2 插件扩展端点 ----
		api.GET("/plugins/ui", middleware.Auth(true), controllers.PluginUI)
		api.POST("/plugins/ui/settings/:plugin", middleware.Auth(true), controllers.PluginUISettingsSave)
		api.POST("/reports", controllers.CreateReport)
		api.POST("/pay/callback/:provider", controllers.PaymentCallback)

		pluginAdmin := api.Group("/admin", middleware.Auth(true), middleware.AdminOnly())
		{
			pluginAdmin.GET("/plugins/global", controllers.PluginGlobalStatus)
			pluginAdmin.POST("/plugins/global", controllers.EnablePluginGlobal)
			pluginAdmin.GET("/plugins/contract/:name", controllers.PluginContractDiagnose)
			pluginAdmin.POST("/backup", middleware.RequireConfirm(), controllers.Backup)
			pluginAdmin.POST("/restore", middleware.RequireConfirm(), controllers.PluginRestore)
		}
	}

	// OT（Open Token）网关：外部程序（VS Studio 插件 / WinForm 工具）
	// 用 /ot/<token>/... 或 X-Nebula-OT 头直接调用网盘模块。
	// 与 /api 隔离：这里只暴露白名单模块，按 token 的 scope 逐个校验。
	otgw := r.Group("/ot/:token", middleware.OTAuth())
	{
		otgw.GET("/health", controllers.OTHealth)
		otgw.GET("/files", controllers.OTFiles)
		otgw.GET("/image/:id", controllers.OTImage)
		otgw.GET("/stream/:id", controllers.OTStream)
	}

	// 插件 HTTP 页面：/ext/<plugin>/* → 反代到插件自己的 HTTP 服务。
	// 宿主完全透传鉴权（插件自负责），但全局开关关闭时一律 404。
	pluginhttp.Global().RegisterRoutes(r)

	r.Match(davAllMethods, "/dav/*p", func(c *gin.Context) {
		if !conf.IsInstalled() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"code": 503, "message": "system not installed"})
			return
		}
		webdav.Handler()(c)
	})

	return r
}

// InitWebDAVRoutes 在 db 初始化后注册自定义 WebDAV 路径路由
func InitWebDAVRoutes(r *gin.Engine) {
	if db.Get() == nil {
		return
	}
	var s models.Setting
	if err := db.Get().Where("`key` = ?", "webdav.path").First(&s).Error; err == nil && s.Value != "" && s.Value != "/dav" {
		p := s.Value
		if !strings.HasSuffix(p, "/") {
			p += "/"
		}
		p += "*p"
		r.Match(davAllMethods, p, func(c *gin.Context) {
			if !conf.IsInstalled() {
				c.JSON(http.StatusServiceUnavailable, gin.H{"code": 503})
				return
			}
			webdav.Handler()(c)
		})
	}
}
