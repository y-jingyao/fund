package handler

import (
	"errors"
	"net/http"
	"time"

	"fundapp/internal/middleware"
	"fundapp/internal/service/auth"

	"github.com/gin-gonic/gin"
)

var errUnauthorized = errors.New("unauthorized")

const CookieName = "fund_session"

type AuthHandler struct {
	authSvc      *auth.Service
	secureCookie bool
	ttl          time.Duration
}

func NewAuthHandler(authSvc *auth.Service, secureCookie bool, ttlHours int) *AuthHandler {
	return &AuthHandler{authSvc: authSvc, secureCookie: secureCookie, ttl: time.Duration(ttlHours) * time.Hour}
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
		errorResponse(c, http.StatusUnauthorized, err)
		return
	}
	c.SetCookie(CookieName, token, int(h.ttl.Seconds()), "/", "", h.secureCookie, true)
	c.SetSameSite(http.SameSiteLaxMode)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	token, _ := c.Cookie(CookieName)
	if token != "" {
		_ = h.authSvc.Logout(c.Request.Context(), token)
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
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
