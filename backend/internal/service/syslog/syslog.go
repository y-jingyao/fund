// Package syslog 记录系统操作日志（登录/登出、账号与设置修改、在线更新、服务启动等）。
package syslog

import (
	"context"

	"fundapp/internal/model"

	"gorm.io/gorm"
)

const maxSystemLogs = 1000

// Service 系统操作日志。
type Service struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Service {
	return &Service{db: db}
}

// Add 追加一条系统日志（保留最近 maxSystemLogs 条）。
func (s *Service) Add(ctx context.Context, category, message string) {
	if s == nil || s.db == nil {
		return
	}
	if len(message) > 1000 {
		message = message[:1000] + "…"
	}
	s.db.WithContext(ctx).Create(&model.SystemLog{Category: category, Message: message})
	s.db.WithContext(ctx).Exec(
		"DELETE FROM system_logs WHERE id NOT IN (SELECT id FROM system_logs ORDER BY id DESC LIMIT ?)", maxSystemLogs)
}
