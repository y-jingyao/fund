package db

import (
	"fmt"
	"os"
	"path/filepath"

	"fundapp/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open 打开 SQLite 数据库并自动迁移。
func Open(path string) (*gorm.DB, error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)", path)
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := gdb.AutoMigrate(
		&model.Fund{},
		&model.FundNav{},
		&model.Transaction{},
		&model.OpeningBalance{},
		&model.FundDividend{},
		&model.AdminUser{},
		&model.Session{},
		&model.TradeDay{},
		&model.AppSetting{},
		&model.SyncLog{},
		&model.AccessLog{},
		&model.SystemLog{},
	); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	// 限制 SQLite 文件权限
	_ = os.Chmod(path, 0o600)
	return gdb, nil
}

// Backup 使用 SQLite 在线备份 API 备份数据库文件。
func Backup(gdb *gorm.DB, destPath string) error {
	sqlDB, err := gdb.DB()
	if err != nil {
		return err
	}
	// VACUUM INTO 生成一致快照（执行无结果集，用 Exec）
	_, err = sqlDB.Exec(fmt.Sprintf("VACUUM main INTO '%s'", destPath))
	return err
}
