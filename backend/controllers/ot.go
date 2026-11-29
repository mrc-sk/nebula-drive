package controllers

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nebula-drive/nebula/internal/cryptox"
	"github.com/nebula-drive/nebula/middleware"
	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
	"github.com/nebula-drive/nebula/pkg/util"
)

// OT（Open Token）端点系统。
//
// OT 是 autoAuto 端点的简化形态：一个带名字与权限范围的令牌，
// 外部程序（VS Studio 插件 / WinForm 工具）拿它调用网盘模块，
// 可通过 URL 路径 /ot/<token>/... 或 X-Nebula-OT 头传递。
//
// 本文件包含：
//   - 令牌管理（创建/列表/撤销），挂在登录用户路由下
//   - OT 网关模块（health / files / image / stream），挂在 /ot/:token 下

const otTokenPrefix = "ot_"

// otValidScopes 允许申请的 scope 白名单——防止调用方任意提权。
var otValidScopes = map[string]bool{
	"files:read":    true,
	"files:write":   true,
	"share:read":    true,
	"images:read":   true,
	"images:stream": true,
	"profile":       true,
}

// otDefaultScopes 未指定 scope 时的最小权限（只读文件 + 读图）。
const otDefaultScopes = "files:read images:read"

type createOTReq struct {
	Name      string   `json:"name" binding:"required"`
	Scopes    []string `json:"scopes"`
	ExpiresIn int64    `json:"expiresIn"` // 秒；0 表示永不过期
}

// CreateOT 创建 OT 令牌（完整 token 仅返回一次）。
// 同时兼容 scopes 数组与 scope 字符串（VSIX 侧发的是 scopes 数组）。
func CreateOT(c *gin.Context) {
	u := middleware.CurrentUser(c)
	var req createOTReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": err.Error()})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "name 不能为空"})
		return
	}
	if len(req.Name) > 128 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "name 过长"})
		return
	}

	scopes := req.Scopes
	if len(scopes) == 0 {
		// 兼容 VSIX 早期版本发的 scope 字符串
		if s := c.PostForm("scope"); s != "" {
			scopes = strings.Fields(s)
		}
	}
	if len(scopes) == 0 {
		scopes = strings.Fields(otDefaultScopes)
	}
	seen := map[string]bool{}
	valid := make([]string, 0, len(scopes))
	for _, s := range scopes {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		if !otValidScopes[s] {
			c.JSON(http.StatusBadRequest, gin.H{
				"code": 400, "message": "非法 scope: " + s,
				"allowed": otScopeList(),
			})
			return
		}
		seen[s] = true
		valid = append(valid, s)
	}

	full := otTokenPrefix + util.RandomStr(32)
	ot := models.OTToken{
		UserID: u.ID,
		Name:   req.Name,
		// 库里只存单向哈希；明文仅本次返回
		Token:  cryptox.TokenHash(full),
		Prefix: full[:len(otTokenPrefix)+8] + "****",
		Scopes: strings.Join(valid, " "),
	}
	if req.ExpiresIn > 0 {
		exp := time.Now().Add(time.Duration(req.ExpiresIn) * time.Second)
		ot.ExpiresAt = &exp
	}
	if err := db.Get().Create(&ot).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"code": 0, "data": gin.H{
		"id":        ot.ID,
		"name":      ot.Name,
		"token":     full, // 仅此一次
		"prefix":    ot.Prefix,
		"scopes":    valid,
		"expiresAt": ot.ExpiresAt,
		"createdAt": ot.CreatedAt,
		"endpoint":  "/ot/" + full,
	}})
}

func otScopeList() []string {
	out := make([]string, 0, len(otValidScopes))
	for s := range otValidScopes {
		out = append(out, s)
	}
	return out
}

// ListOTs 列出我的 OT 令牌（不返回完整 token）。
func ListOTs(c *gin.Context) {
	u := middleware.CurrentUser(c)
	var tokens []models.OTToken
	db.Get().Where("user_id = ?", u.ID).Order("id desc").Find(&tokens)
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": tokens})
}

// RevokeOT 撤销 OT 令牌（软撤销，保留审计记录）。
func RevokeOT(c *gin.Context) {
	u := middleware.CurrentUser(c)
	id, _ := strconv.Atoi(c.Param("id"))
	res := db.Get().Model(&models.OTToken{}).
		Where("id = ? AND user_id = ?", id, u.ID).
		Update("revoked", true)
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"code": 1, "message": "not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0})
}

// OTHealth OT 网关健康探针（不消耗 files 权限，任何有效令牌可调用）。
func OTHealth(c *gin.Context) {
	ot := middleware.CurrentOT(c)
	c.JSON(http.StatusOK, gin.H{
		"code": 0, "ok": true,
		"data": gin.H{
			"tokenName": ot.Name,
			"prefix":    ot.Prefix,
			"scopes":    strings.Fields(ot.Scopes),
		},
	})
}

// OTFiles OT 网关：列出调用者的文件（需 files:read）。
func OTFiles(c *gin.Context) {
	ot := middleware.CurrentOT(c)
	if !middleware.OTHasScope(ot, "files:read") {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "scope files:read required"})
		return
	}
	parentID := uint(0)
	if s := c.Query("parentId"); s != "" {
		if n, err := strconv.ParseUint(s, 10, 32); err == nil {
			parentID = uint(n)
		}
	}
	var files []models.File
	q := db.Get().Where("owner_id = ? AND parent_id = ?", ot.UserID, parentID)
	q = q.Order("is_dir desc, name asc").Limit(500).Find(&files)
	if q.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": q.Error.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": files})
}

// OTImage OT 网关：按文件 ID 回传图片字节（需 images:read）。
// 直接写二进制，便于 NdbImage 控件的 GetImageAsync 消费。
func OTImage(c *gin.Context) {
	ot := middleware.CurrentOT(c)
	if !middleware.OTHasScope(ot, "images:read") {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "scope images:read required"})
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	var f models.File
	if err := db.Get().Where("id = ? AND owner_id = ?", id, ot.UserID).First(&f).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "file not found"})
		return
	}
	if f.IsDir {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "not a file"})
		return
	}
	h, err := handlerForFile(&f)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}
	rc, err := h.Get(f.SourceName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}
	ct := f.MimeType
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Data(http.StatusOK, ct, data)
}

// OTStream OT 网关：服务端实时回传图片（SSE，需 images:stream）。
//
// 协议：持续输出 `data:<base64>\n\n`。每当目标图片文件 mtime 变化即推一帧；
// 无变化时每 2 秒推送当前帧作为心跳，保证客户端（VSIX 的 StreamImagesAsync）
// 始终有数据、不会因空闲超时断开。
func OTStream(c *gin.Context) {
	ot := middleware.CurrentOT(c)
	if !middleware.OTHasScope(ot, "images:stream") {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "scope images:stream required"})
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	var f models.File
	if err := db.Get().Where("id = ? AND owner_id = ?", id, ot.UserID).First(&f).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "file not found"})
		return
	}
	if f.IsDir {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": "not a file"})
		return
	}
	h, err := handlerForFile(&f)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": err.Error()})
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "streaming unsupported"})
		return
	}

	// 每 2 秒重读一次文件并推帧。文件被外部更新后客户端自动看到新画面。
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	readFrame := func() (string, bool) {
		rc, err := h.Get(f.SourceName)
		if err != nil {
			return "", false
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, 8<<20)) // 单帧上限 8MB
		if err != nil || len(data) == 0 {
			return "", false
		}
		return base64.StdEncoding.EncodeToString(data), true
	}

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if frame, ok := readFrame(); ok {
			fmt.Fprintf(c.Writer, "data:%s\n\n", frame)
			flusher.Flush()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
