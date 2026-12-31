package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config 应用配置。所有字段可用环境变量覆盖（FUN_前缀）。
type Config struct {
	// Server
	Addr     string `json:"addr"`     // 监听地址，如 ":8080"
	DataDir  string `json:"data_dir"` // SQLite 与备份存放目录
	TimeZone string `json:"timezone"` // 统一时区，默认 Asia/Shanghai
	WebDist  string `json:"web_dist"` // 前端构建产物目录（存在时由后端直接托管）

	// Auth
	SessionTTLHours int `json:"session_ttl_hours"` // 会话有效期（小时）
	SecureCookie    bool `json:"secure_cookie"`     // HTTPS 环境下置 true
	// 初始管理员密码：首次启动且无 admin 用户时使用，仅环境变量传入（不落盘）。
	AdminUsername string `json:"-"`
	AdminPassword string `json:"-"`

	// Datasource
	HTTPTimeoutSeconds int `json:"http_timeout_seconds"`

	// 在线更新（GitHub Releases）
	UpdateRepo  string `json:"update_repo"`  // GitHub 仓库 "owner/repo"，留空则禁用在线更新
	UpdateToken string `json:"-"`            // 可选：FUN_UPDATE_TOKEN，私有仓库/提高 API 限额

	// Scheduler（cron 表达式，空字符串表示禁用）
	NavSyncCron   string `json:"nav_sync_cron"`   // 正式净值同步
	InfoSyncCron  string `json:"info_sync_cron"`  // 基金资料更新
	MissingCron   string `json:"missing_cron"`    // 净值缺失检查
	DividendCron  string `json:"dividend_cron"`   // 分红数据更新
	CalendarCron  string `json:"calendar_cron"`   // 交易日历更新（预留）
	BackupCron    string `json:"backup_cron"`     // 数据库备份
	BackupKeepNum int    `json:"backup_keep_num"` // 保留备份份数
}

func Default() Config {
	return Config{
		Addr:               ":8080",
		DataDir:            "data",
		TimeZone:           "Asia/Shanghai",
		WebDist:            "web",
		SessionTTLHours:    168, // 7 天
		SecureCookie:       false,
		HTTPTimeoutSeconds: 20,
		NavSyncCron:        "0 21 * * *",   // 每日 21:00（北京时间）
		InfoSyncCron:       "30 3 * * *",   // 每日 03:30
		MissingCron:        "0 6 * * *",    // 每日 06:00
		DividendCron:       "30 21 * * *",  // 每日 21:30（北京时间）
		CalendarCron:       "30 8 * * *",   // 每日 08:30 自动同步交易日历
		BackupCron:         "0 16 * * *",   // 每日 16:00
		BackupKeepNum:      7,
		UpdateRepo:         "y-jingyao/fund", // GitHub 仓库（在线检查/更新）
	}
}

// Load 读取 config.json（若存在），再用环境变量覆盖。
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return cfg, fmt.Errorf("read config: %w", err)
			}
		} else if err := json.Unmarshal(b, &cfg); err != nil {
			return cfg, fmt.Errorf("parse config: %w", err)
		}
	}
	envStr(&cfg.Addr, "FUN_ADDR")
	envStr(&cfg.DataDir, "FUN_DATA_DIR")
	envStr(&cfg.TimeZone, "FUN_TIMEZONE")
	envStr(&cfg.AdminUsername, "FUN_ADMIN_USERNAME")
	envStr(&cfg.AdminPassword, "FUN_ADMIN_PASSWORD")
	envStr(&cfg.UpdateRepo, "FUN_UPDATE_REPO")
	envStr(&cfg.UpdateToken, "FUN_UPDATE_TOKEN")
	envBool(&cfg.SecureCookie, "FUN_SECURE_COOKIE")
	envInt(&cfg.SessionTTLHours, "FUN_SESSION_TTL_HOURS")
	if cfg.DataDir == "" {
		cfg.DataDir = "data"
	}
	return cfg, nil
}

// DBPath 返回 SQLite 文件路径。
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "fund.db")
}

func envStr(dst *string, key string) {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		*dst = v
	}
}

func envBool(dst *bool, key string) {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		b, err := strconv.ParseBool(v)
		if err == nil {
			*dst = b
		}
	}
}

func envInt(dst *int, key string) {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			*dst = n
		}
	}
}
