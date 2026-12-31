package handler

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"fundapp/internal/middleware"
	"fundapp/internal/service/auth"
	"fundapp/internal/service/syslog"

	"github.com/gin-gonic/gin"
)

var errUnauthorized = errors.New("unauthorized")

const CookieName = "fund_session"

type AuthHandler struct {
	authSvc      *auth.Service
	secureCookie bool
	ttl          time.Duration
	sysLog       *syslog.Service
}

func NewAuthHandler(authSvc *auth.Service, secureCookie bool, ttlHours int, sysLog *syslog.Service) *AuthHandler {
	return &AuthHandler{authSvc: authSvc, secureCookie: secureCookie, ttl: time.Duration(ttlHours) * time.Hour, sysLog: sysLog}
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	token, err := h.authSvc.Login(c.Request.Context(), req.Username, req.Password, c.ClientIP())
	if err != nil {
		h.sysLog.Add(c.Request.Context(), "auth", fmt.Sprintf("登录失败：%s（IP %s）", req.Username, c.ClientIP()))
		errorResponse(c, http.StatusUnauthorized, err)
		return
	}
	h.sysLog.Add(c.Request.Context(), "auth", fmt.Sprintf("登录成功：%s（IP %s）", req.Username, c.ClientIP()))
	c.SetCookie(CookieName, token, int(h.ttl.Seconds()), "/", "", h.secureCookie, true)
	c.SetSameSite(http.SameSiteLaxMode)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	token, _ := c.Cookie(CookieName)
	if token != "" {
		_ = h.authSvc.Logout(c.Request.Context(), token)
	}
	if u := middleware.CurrentUser(c); u != nil {
		h.sysLog.Add(c.Request.Context(), "auth", fmt.Sprintf("退出登录：%s", u.Username))
	}
	c.SetCookie(CookieName, "", -1, "/", "", h.secureCookie, true)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) Me(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		errorResponse(c, http.StatusUnauthorized, errUnauthorized)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": user.ID, "username": user.Username})
}

type passwordRequest struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		errorResponse(c, http.StatusUnauthorized, errUnauthorized)
		return
	}
	var req passwordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	if err := h.authSvc.ChangePassword(c.Request.Context(), user.ID, req.OldPassword, req.NewPassword); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	h.sysLog.Add(c.Request.Context(), "auth", fmt.Sprintf("修改密码：%s", user.Username))
	c.SetCookie(CookieName, "", -1, "/", "", h.secureCookie, true)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type usernameRequest struct {
	Username string `json:"username" binding:"required"`
}

// ChangeUsername 修改账号名（不影响当前会话）。
func (h *AuthHandler) ChangeUsername(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		errorResponse(c, http.StatusUnauthorized, errUnauthorized)
		return
	}
	var req usernameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	if err := h.authSvc.ChangeUsername(c.Request.Context(), user.ID, req.Username); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	h.sysLog.Add(c.Request.Context(), "auth", fmt.Sprintf("修改账号名：%s → %s", user.Username, req.Username))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
