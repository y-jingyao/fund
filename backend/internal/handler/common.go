// Package handler HTTP API 处理器。
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// errorResponse 统一错误响应。
func errorResponse(c *gin.Context, status int, err error) {
	c.JSON(status, gin.H{"error": err.Error()})
}

func abortIfErr(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}
	switch {
	case errors.Is(err, http.ErrHandlerTimeout):
		errorResponse(c, http.StatusInternalServerError, err)
	default:
		errorResponse(c, statusOf(err), err)
	}
	return true
}

func statusOf(err error) int {
	msg := err.Error()
	switch msg {
	case "fund not found", "transaction not found":
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}
