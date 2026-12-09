// Package middleware HTTP 中间件。
package middleware

import (
	"errors"
	"net/http"

	"fundapp/internal/model"
	"fundapp/internal/service/auth"

	"github.com/gin-gonic/gin"
)

const CookieName = "fund_session"

var ErrUnauthorized = errors.New("unauthorized")

const ctxUserKey = "current_user"

// RequireAuth 会话认证：Cookie 中的 Token 校验成功后注入用户。
func RequireAuth(authSvc *auth.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(CookieName)
		if err != nil || token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		user, err := authSvc.Validate(c.Request.Context(), token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		c.Set(ctxUserKey, user)
		c.Next()
	}
}

// CurrentUser 从上下文取用户。
func CurrentUser(c *gin.Context) *model.AdminUser {
	v, ok := c.Get(ctxUserKey)
	if !ok {
		return nil
	}
	user, _ := v.(*model.AdminUser)
	return user
}
