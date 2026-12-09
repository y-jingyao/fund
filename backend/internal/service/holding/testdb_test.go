package holding

import (
	"fundapp/internal/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// openTestDB 打开内存 SQLite 并迁移全部模型。
func openTestDB() (*gorm.DB, error) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		return nil, err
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
	); err != nil {
		return nil, err
	}
	return gdb, nil
}
