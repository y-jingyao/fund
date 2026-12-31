package middleware

import (
	"strings"
	"time"

	"fundapp/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 访问日志保留条数
const maxAccessLogs = 2000

// AccessLog 记录 /api 接口访问日志（跳过 /api/auth/me 轮询）。
func AccessLog(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		c.Next()
		if !strings.HasPrefix(path, "/api/") || path == "/api/auth/me" {
			return
		}
		entry := model.AccessLog{
			Method:    c.Request.Method,
			Path:      path,
			Status:    c.Writer.Status(),
			LatencyMs: time.Since(start).Milliseconds(),
			IP:        c.ClientIP(),
		}
		db.Create(&entry)
		db.Exec("DELETE FROM access_logs WHERE id NOT IN (SELECT id FROM access_logs ORDER BY id DESC LIMIT ?)", maxAccessLogs)
	}
}
