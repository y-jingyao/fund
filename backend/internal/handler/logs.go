package handler

import (
	"net/http"

	"fundapp/internal/model"
	syncsvc "fundapp/internal/service/sync"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// LogsHandler 日志查询：同步日志、访问日志、系统日志。
type LogsHandler struct {
	db      *gorm.DB
	syncSvc *syncsvc.Service
}

func NewLogsHandler(db *gorm.DB, syncSvc *syncsvc.Service) *LogsHandler {
	return &LogsHandler{db: db, syncSvc: syncSvc}
}

func logLimitOffset(c *gin.Context, def, max int) (int, int) {
	limit := def
	if v := c.Query("limit"); v != "" {
		if n, err := parseUint(v); err == nil && n > 0 && n <= uint(max) {
			limit = int(n)
		}
	}
	offset := 0
	if v := c.Query("offset"); v != "" {
		if n, err := parseUint(v); err == nil {
			offset = int(n)
		}
	}
	return limit, offset
}

// SyncLogs GET /api/logs?task=&failed=&limit=&offset= 同步任务日志（分页）。
func (h *LogsHandler) SyncLogs(c *gin.Context) {
	limit, offset := logLimitOffset(c, 50, 200)
	q := syncsvc.SyncLogQuery{Task: c.Query("task"), Limit: limit, Offset: offset}
	switch c.Query("failed") {
	case "1":
		b := true
		q.Failed = &b
	case "0":
		b := false
		q.Failed = &b
	}
	items, total, err := h.syncSvc.QueryLogs(c.Request.Context(), q)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// AccessLogs GET /api/logs/access?failed=&limit=&offset= 接口访问日志（分页）。
func (h *LogsHandler) AccessLogs(c *gin.Context) {
	limit, offset := logLimitOffset(c, 50, 200)
	build := func() *gorm.DB {
		t := h.db.WithContext(c.Request.Context()).Model(&model.AccessLog{})
		switch c.Query("failed") {
		case "1":
			t = t.Where("status >= ?", 400)
		case "0":
			t = t.Where("status < ?", 400)
		}
		if m := c.Query("method"); m != "" {
			t = t.Where("method = ?", m)
		}
		return t
	}
	var total int64
	if abortIfErr(c, build().Count(&total).Error) {
		return
	}
	var rows []model.AccessLog
	if abortIfErr(c, build().Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error) {
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"id": r.ID, "method": r.Method, "path": r.Path, "status": r.Status,
			"latency_ms": r.LatencyMs, "ip": r.IP, "created_at": r.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// SystemLogs GET /api/logs/system?category=&limit=&offset= 系统操作日志（分页）。
func (h *LogsHandler) SystemLogs(c *gin.Context) {
	limit, offset := logLimitOffset(c, 50, 200)
	build := func() *gorm.DB {
		t := h.db.WithContext(c.Request.Context()).Model(&model.SystemLog{})
		if cat := c.Query("category"); cat != "" {
			t = t.Where("category = ?", cat)
		}
		return t
	}
	var total int64
	if abortIfErr(c, build().Count(&total).Error) {
		return
	}
	var rows []model.SystemLog
	if abortIfErr(c, build().Order("id DESC").Offset(offset).Limit(limit).Find(&rows).Error) {
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"id": r.ID, "category": r.Category, "message": r.Message, "created_at": r.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}
