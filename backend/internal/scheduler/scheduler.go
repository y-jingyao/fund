// Package scheduler 定时任务调度（Go Cron）。
// cron 一律按 cfg.TimeZone（默认 Asia/Shanghai，北京时间）触发；
// 各任务触发时间可在设置页修改（存 app_settings，覆盖配置默认值），保存后热重载生效。
package scheduler

import (
	"context"
	"fmt"
	"log"
	"time"

	"fundapp/internal/config"
	"fundapp/internal/model"
	syncsvc "fundapp/internal/service/sync"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

// Task 定时任务定义。
type Task struct {
	Name    string                     // 任务标识（API 与设置键使用）
	Label   string                     // 中文名
	Default func(config.Config) string // 配置中的默认 cron
	run     func()                     // 任务体
}

// TaskSpec 任务当前生效的 cron 表达式。
type TaskSpec struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Spec  string `json:"spec"` // 5 段标准 cron
}

// Scheduler 定时任务。
type Scheduler struct {
	cron  *cron.Cron
	db    *gorm.DB
	cfg   config.Config
	tasks []Task
}

// New 创建调度器并注册任务（cron 表达式为空则跳过该任务）。
func New(cfg config.Config, syncSvc *syncsvc.Service, db *gorm.DB) *Scheduler {
	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		log.Printf("scheduler: invalid timezone %q, fallback to local: %v", cfg.TimeZone, err)
		loc = time.Local
	}
	ctx := context.Background()
	s := &Scheduler{
		cron: cron.New(cron.WithLocation(loc)),
		db:   db,
		cfg:  cfg,
	}
	s.tasks = []Task{
		{Name: "nav", Label: "正式净值同步", Default: func(c config.Config) string { return c.NavSyncCron }, run: func() { syncSvc.SyncAllNavs(ctx) }},
		{Name: "dividend", Label: "分红数据同步", Default: func(c config.Config) string { return c.DividendCron }, run: func() { syncSvc.SyncAllDividends(ctx) }},
		{Name: "backup", Label: "数据库备份", Default: func(c config.Config) string { return c.BackupCron }, run: func() { _ = syncSvc.Backup(ctx) }},
		{Name: "calendar", Label: "交易日历同步", Default: func(c config.Config) string { return c.CalendarCron }, run: func() { _ = syncSvc.SyncCalendar(ctx) }},
		{Name: "info", Label: "基金资料更新", Default: func(c config.Config) string { return c.InfoSyncCron }, run: func() { syncSvc.RefreshProfiles(ctx) }},
		{Name: "missing", Label: "净值缺失检查", Default: func(c config.Config) string { return c.MissingCron }, run: func() { syncSvc.CheckMissingNavs(ctx) }},
	}
	s.Reload()
	return s
}

// settingKey 任务在 app_settings 中的覆盖键。
func settingKey(taskName string) string { return "cron:" + taskName }

// EffectiveSpecs 各任务当前生效的 cron 表达式（设置覆盖优先于配置默认）。
func (s *Scheduler) EffectiveSpecs() []TaskSpec {
	overrides := map[string]string{}
	var rows []model.AppSetting
	if err := s.db.Where("setting_key LIKE ?", "cron:%").Find(&rows).Error; err != nil {
		log.Printf("scheduler: load cron overrides: %v", err)
	}
	for _, r := range rows {
		overrides[r.SettingKey] = r.SettingValue
	}
	out := make([]TaskSpec, 0, len(s.tasks))
	for _, t := range s.tasks {
		spec := t.Default(s.cfg)
		if v, ok := overrides[settingKey(t.Name)]; ok && v != "" {
			spec = v
		}
		out = append(out, TaskSpec{Name: t.Name, Label: t.Label, Spec: spec})
	}
	return out
}

// SetTaskSpecs 批量修改任务触发时间（cron 表达式）：先全部校验通过，
// 再持久化到 app_settings 并热重载；任一无效则全部不生效。
// spec 为空字符串表示恢复配置默认值。
func (s *Scheduler) SetTaskSpecs(specs map[string]string) error {
	// 第一遍：全部校验
	for name, spec := range specs {
		found := false
		for i := range s.tasks {
			if s.tasks[i].Name == name {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("未知任务：%s", name)
		}
		if spec != "" {
			if _, err := cron.ParseStandard(spec); err != nil {
				return fmt.Errorf("无效的 cron 表达式：%v", err)
			}
		}
	}
	// 第二遍：持久化
	for name, spec := range specs {
		key := settingKey(name)
		if spec == "" {
			// 恢复默认：删除覆盖
			if err := s.db.Where("setting_key = ?", key).Delete(&model.AppSetting{}).Error; err != nil {
				return err
			}
			continue
		}
		var st model.AppSetting
		err := s.db.Where("setting_key = ?", key).First(&st).Error
		if err == nil {
			if err := s.db.Model(&st).Update("setting_value", spec).Error; err != nil {
				return err
			}
		} else if err := s.db.Create(&model.AppSetting{SettingKey: key, SettingValue: spec}).Error; err != nil {
			return err
		}
	}
	s.Reload()
	return nil
}

// Reload 按当前生效的表达式重新注册全部任务。
func (s *Scheduler) Reload() {
	for _, e := range s.cron.Entries() {
		s.cron.Remove(e.ID)
	}
	specs := map[string]string{}
	for _, eff := range s.EffectiveSpecs() {
		specs[eff.Name] = eff.Spec
	}
	for _, t := range s.tasks {
		spec := specs[t.Name]
		if spec == "" {
			continue
		}
		task := t
		if _, err := s.cron.AddFunc(spec, func() {
			defer func() {
				if r := recover(); r != nil {
					log.Printf("scheduler: job %s panic: %v", task.Name, r)
				}
			}()
			task.run()
		}); err != nil {
			log.Printf("scheduler: invalid cron %q for %s: %v", spec, task.Name, err)
		}
	}
}

// Start 启动调度。
func (s *Scheduler) Start() { s.cron.Start() }

// Stop 停止调度。
func (s *Scheduler) Stop() { s.cron.Stop() }
