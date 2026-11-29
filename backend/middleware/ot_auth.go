package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nebula-drive/nebula/internal/cryptox"
	"github.com/nebula-drive/nebula/models"
	"github.com/nebula-drive/nebula/pkg/db"
)

// OT 令牌在 context 中的键。
const CtxOTKey = "current_ot"

// OTAuth 校验 OT（Open Token）令牌。
//
// 令牌来源优先级：
//  1. URL 路径参数 :token（/ot/<token>/...）
//  2. X-Nebula-OT 请求头
//  3. ?ot=<token> 查询参数
//
// 库里只存 SHA-256 哈希；明文查询是迁移兜底（同 findPAT）。
// 校验通过后把 OTToken 写入 context，供 handler 做 scope 判定。
func OTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 依次尝试三种传递方式，取第一个能命中有效令牌的。
		// 不做死板优先级：/ot/<占位>/... + X-Nebula-OT 头也是合法用法，
		// 若只认路径就会把头里的真令牌忽略掉（曾因此让头传递场景全部 401）。
		var ot *models.OTToken
		candidates := otCandidates(c)
		for _, tok := range candidates {
			if tok == "" {
				continue
			}
			if found := findOT(tok); found != nil {
				ot = found
				break
			}
		}
		if len(candidates) == 0 || (candidates[0] == "" && candidates[1] == "" && candidates[2] == "") {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				gin.H{"code": 401, "message": "missing OT token"})
			return
		}
		if ot == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				gin.H{"code": 401, "message": "invalid OT token"})
			return
		}
		if ot.Revoked {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				gin.H{"code": 401, "message": "OT token revoked"})
			return
		}
		if ot.ExpiresAt != nil && ot.ExpiresAt.Before(time.Now()) {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				gin.H{"code": 401, "message": "OT token expired"})
			return
		}
		var u models.User
		if err := db.Get().First(&u, ot.UserID).Error; err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				gin.H{"code": 401, "message": "OT owner not found"})
			return
		}
		db.Get().Model(ot).Update("last_used_at", time.Now())
		c.Set(CtxUserKey, &u)
		c.Set(CtxOTKey, ot)
		c.Set("ot_scopes", ot.Scopes)
		c.Next()
	}
}

// otCandidates 返回令牌的所有候选来源：路径参数、请求头、查询参数。
// 顺序即尝试顺序，但任一来源命中有效令牌即可放行（见 OTAuth）。
func otCandidates(c *gin.Context) [3]string {
	return [3]string{
		c.Param("token"),
		c.GetHeader("X-Nebula-OT"),
		c.Query("ot"),
	}
}

func findOT(tok string) *models.OTToken {
	var ot models.OTToken
	if err := db.Get().Where("token = ?", cryptox.TokenHash(tok)).First(&ot).Error; err == nil {
		return &ot
	}
	// 迁移兜底：存量明文令牌
	if err := db.Get().Where("token = ?", tok).First(&ot).Error; err == nil {
		return &ot
	}
	return nil
}

// CurrentOT 从 context 取当前 OT 令牌；非 OT 请求返回 nil。
func CurrentOT(c *gin.Context) *models.OTToken {
	v, ok := c.Get(CtxOTKey)
	if !ok {
		return nil
	}
	ot, _ := v.(*models.OTToken)
	return ot
}

// OTHasScope 判断 OT 令牌是否具备某权限。
// scope 以空格分隔；"*" 表示全部权限（仅内部/管理员可签发，白名单不含）。
func OTHasScope(ot *models.OTToken, scope string) bool {
	if ot == nil || scope == "" {
		return false
	}
	for _, s := range strings.Fields(ot.Scopes) {
		if s == "*" || strings.EqualFold(s, scope) {
			return true
		}
	}
	return false
}
