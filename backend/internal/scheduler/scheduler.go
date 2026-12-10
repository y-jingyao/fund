// Package scheduler 定时任务调度（Go Cron）。
package scheduler

import (
	"context"
	"log"
	"time"

	"fundapp/internal/config"
	syncsvc "fundapp/internal/service/sync"

	"github.com/robfig/cron/v3"
)

// Scheduler 定时任务。
type Scheduler struct {
	cron *cron.Cron
}

// New 创建调度器并注册任务（cron 表达式为空则跳过该任务）。
// cron 按 cfg.TimeZone（默认 Asia/Shanghai，北京时间）触发，不受服务器系统时区影响。
func New(cfg config.Config, syncSvc *syncsvc.Service) *Scheduler {
	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		log.Printf("scheduler: invalid timezone %q, fallback to local: %v", cfg.TimeZone, err)
		loc = time.Local
	}
	c := cron.New(cron.WithLocation(loc))
	register := func(spec string, name string, job func()) {
		if spec == "" {
			return
		}
		if _, err := c.AddFunc(spec, func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("scheduler: job %s panic: %v", name, r)
				}
			}()
			job()
		}); err != nil {
			log.Printf("scheduler: invalid cron %q for %s: %v", spec, name, err)
		}
	}

	ctx := context.Background()
	register(cfg.NavSyncCron, "nav-sync", func() { syncSvc.SyncAllNavs(ctx) })
	register(cfg.InfoSyncCron, "profile-refresh", func() { syncSvc.RefreshProfiles(ctx) })
	register(cfg.MissingCron, "missing-check", func() { syncSvc.CheckMissingNavs(ctx) })
	register(cfg.DividendCron, "dividend-sync", func() { syncSvc.SyncAllDividends(ctx) })
	register(cfg.CalendarCron, "calendar-sync", func() { _ = syncSvc.SyncCalendar(ctx) })
	register(cfg.BackupCron, "db-backup", func() { _ = syncSvc.Backup(ctx) })
	return &Scheduler{cron: c}
}

// Start 启动调度。
func (s *Scheduler) Start() { s.cron.Start() }

// Stop 停止调度。
func (s *Scheduler) Stop() { s.cron.Stop() }
