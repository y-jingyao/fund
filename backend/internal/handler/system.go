package handler

import (
	"fmt"
	"net/http"
	"time"

	"fundapp/internal/service/syslog"
	"fundapp/internal/service/updater"

	"github.com/gin-gonic/gin"
)

// SystemHandler 系统版本与在线更新。
type SystemHandler struct {
	updater *updater.Service
	sysLog  *syslog.Service
}

func NewSystemHandler(u *updater.Service, sysLog *syslog.Service) *SystemHandler {
	return &SystemHandler{updater: u, sysLog: sysLog}
}

// Version 检查当前版本与最新版本。
func (h *SystemHandler) Version(c *gin.Context) {
	c.JSON(http.StatusOK, h.updater.Check(c.Request.Context()))
}

// Update 下载并替换为新版本，随后自动重启进程。
func (h *SystemHandler) Update(c *gin.Context) {
	info, err := h.updater.Update(c.Request.Context())
	if err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	h.sysLog.Add(c.Request.Context(), "update", fmt.Sprintf("触发在线更新：%s → %s", info.Current, info.Latest))
	c.JSON(http.StatusOK, info)
	// 响应返回后重启进程
	go h.updater.Restart(800 * time.Millisecond)
}
