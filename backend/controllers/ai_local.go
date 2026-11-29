package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nebula-drive/nebula/internal/ai"
	"github.com/nebula-drive/nebula/internal/localai"
	"github.com/nebula-drive/nebula/middleware"
	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
)

// AI 免插件一键启用的管理端点。全部需要管理员权限。

// AILocalDisclaimer 返回免责声明文本（前端弹窗展示）。
func AILocalDisclaimer(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": gin.H{
		"version": localai.DisclaimerVersion,
		"text":    localai.Disclaimer(),
	}})
}

// AILocalStatus 返回一键启用状态（前端轮询）。
func AILocalStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": localai.GetStatus()})
}

// AILocalAccept 记录管理员同意免责声明。
func AILocalAccept(c *gin.Context) {
	u := middleware.CurrentUser(c)
	if err := localai.Accept(u.UserName); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": err.Error()})
		return
	}
	_ = db.Get().Create(&models.AuditLog{
		UserID: u.ID, UserName: u.UserName, Action: "ai_local_disclaimer_accepted",
		Target: "ai-local", IP: c.ClientIP(), UA: c.Request.UserAgent(),
		Detail: "version=" + localai.DisclaimerVersion,
	}).Error
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": localai.GetStatus()})
}

// AILocalEnable 一键启用：下载运行时+模型、启动网关、自动配置网盘 AI。
// 未同意免责声明时直接 403。
func AILocalEnable(c *gin.Context) {
	if !localai.IsAccepted() {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "请先同意免责声明"})
		return
	}
	if err := localai.Enable(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": err.Error()})
		return
	}
	// 自动把网盘 AI 配置指向本地网关，省去手填端点。
	cfg := ai.LoadConfig()
	cfg.Enabled = true
	cfg.BaseURL = localai.LocalURL
	cfg.APIKey = "local" // 本地网关不校验 key，占位以通过 available 判定
	cfg.Model = localai.LocalModel
	cfg.Provider = "" // 走内置 OpenAI 兼容网关，不用注册型 Provider
	if cfg.TimeoutSec < 60 {
		cfg.TimeoutSec = 120 // 本地小模型推理较慢，给足超时
	}
	if err := ai.SaveConfig(cfg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "配置本地网关失败：" + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": localai.GetStatus()})
}

// AILocalStop 停止本地网关（不删文件）。
func AILocalStop(c *gin.Context) {
	if err := localai.Disable(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 1, "message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": localai.GetStatus()})
}
