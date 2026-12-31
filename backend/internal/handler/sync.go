package handler

import (
	"net/http"

	syncsvc "fundapp/internal/service/sync"

	"github.com/gin-gonic/gin"
)

type SyncHandler struct {
	syncSvc *syncsvc.Service
}

func NewSyncHandler(syncSvc *syncsvc.Service) *SyncHandler {
	return &SyncHandler{syncSvc: syncSvc}
}

// Status 同步状态汇总。
func (h *SyncHandler) Status(c *gin.Context) {
	items, err := h.syncSvc.Status(c.Request.Context())
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, items)
}

// Logs 最近同步日志（历史记录，按时间倒序）。
func (h *SyncHandler) Logs(c *gin.Context) {
	limit := 100
	if v := c.Query("limit"); v != "" {
		if n, err := parseUint(v); err == nil && n > 0 && n <= 300 {
			limit = int(n)
		}
	}
	items, err := h.syncSvc.Logs(c.Request.Context(), limit)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, items)
}

// QueryLogs 分页查询同步日志（支持按任务、状态过滤），返回 {items, total}。
func (h *SyncHandler) QueryLogs(c *gin.Context) {
	q := syncsvc.SyncLogQuery{Task: c.Query("task"), Limit: 50}
	if v := c.Query("limit"); v != "" {
		if n, err := parseUint(v); err == nil && n > 0 && n <= 200 {
			q.Limit = int(n)
		}
	}
	if v := c.Query("offset"); v != "" {
		if n, err := parseUint(v); err == nil {
			q.Offset = int(n)
		}
	}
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

// RunRequest 手动触发同步。
type RunRequest struct {
	Task string `json:"task" binding:"required"` // nav / dividend / profile / calendar / missing / backup / all
}

func (h *SyncHandler) Run(c *gin.Context) {
	var req RunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	ctx := c.Request.Context()
	var err error
	switch req.Task {
	case "nav":
		h.syncSvc.SyncAllNavs(ctx)
	case "dividend":
		h.syncSvc.SyncAllDividends(ctx)
	case "profile":
		h.syncSvc.RefreshProfiles(ctx)
	case "calendar":
		err = h.syncSvc.SyncCalendar(ctx)
	case "missing":
		h.syncSvc.CheckMissingNavs(ctx)
	case "backup":
		err = h.syncSvc.Backup(ctx)
	case "all":
		err = h.syncSvc.SyncCalendar(ctx)
		h.syncSvc.RefreshProfiles(ctx)
		h.syncSvc.SyncAllNavs(ctx)
		h.syncSvc.SyncAllDividends(ctx)
		h.syncSvc.CheckMissingNavs(ctx)
	default:
		errorResponse(c, http.StatusBadRequest, errStr2("未知任务类型"))
		return
	}
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type errStr2 string

func (e errStr2) Error() string { return string(e) }
