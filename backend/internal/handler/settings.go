package handler

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"fundapp/internal/scheduler"
	"fundapp/internal/service/syslog"

	"github.com/gin-gonic/gin"
)

// SettingsHandler 系统设置（定时任务触发时间等）。
type SettingsHandler struct {
	sched  *scheduler.Scheduler
	sysLog *syslog.Service
}

func NewSettingsHandler(sched *scheduler.Scheduler, sysLog *syslog.Service) *SettingsHandler {
	return &SettingsHandler{sched: sched, sysLog: sysLog}
}

var hhmmRe = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)

// specToHHMM 将每日型 cron（m h * * *）转为 HH:mm；非每日型原样返回原始表达式。
func specToHHMM(spec string) string {
	fields := strings.Fields(spec)
	if len(fields) == 5 && fields[2] == "*" && fields[3] == "*" && fields[4] == "*" {
		if m, err1 := strconv.Atoi(fields[0]); err1 == nil {
			if h, err2 := strconv.Atoi(fields[1]); err2 == nil && m < 60 && h < 24 {
				return fmt.Sprintf("%02d:%02d", h, m)
			}
		}
	}
	return spec
}

// GetCron 返回各定时任务当前生效的触发时间（HH:mm，北京时间）。
func (h *SettingsHandler) GetCron(c *gin.Context) {
	specs := h.sched.EffectiveSpecs()
	out := make([]gin.H, 0, len(specs))
	for _, s := range specs {
		out = append(out, gin.H{"name": s.Name, "label": s.Label, "time": specToHHMM(s.Spec), "spec": s.Spec})
	}
	c.JSON(http.StatusOK, out)
}

// UpdateCron 批量修改任务触发时间（原子：任一无效则全部不生效）。
// 接受 "HH:mm"（转为每日 cron）或完整 5 段 cron 表达式，空字符串恢复默认。
func (h *SettingsHandler) UpdateCron(c *gin.Context) {
	var req map[string]string
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	specs := make(map[string]string, len(req))
	for name, v := range req {
		if m := hhmmRe.FindStringSubmatch(v); m != nil {
			specs[name] = fmt.Sprintf("%s %s * * *", m[2], m[1])
		} else {
			specs[name] = v
		}
	}
	if err := h.sched.SetTaskSpecs(specs); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	if len(req) > 0 {
		parts := make([]string, 0, len(req))
		for name, v := range req {
			parts = append(parts, fmt.Sprintf("%s=%s", name, v))
		}
		h.sysLog.Add(c.Request.Context(), "settings", "修改定时任务时间："+strings.Join(parts, "，"))
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
