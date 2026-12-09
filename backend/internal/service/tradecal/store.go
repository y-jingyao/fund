package tradecal

import (
	"context"

	"fundapp/internal/model"

	"gorm.io/gorm"
)

// GormStore 基于 GORM 的交易日持久层（trade_days 表）。
type GormStore struct {
	db *gorm.DB
}

func NewGormStore(db *gorm.DB) *GormStore {
	return &GormStore{db: db}
}

func (s *GormStore) AllDates(ctx context.Context) (map[string]bool, error) {
	var days []model.TradeDay
	if err := s.db.WithContext(ctx).Find(&days).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(days))
	for _, d := range days {
		out[d.Date] = true
	}
	return out, nil
}

func (s *GormStore) UpsertDates(ctx context.Context, dates []string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, d := range dates {
			var existing model.TradeDay
			err := tx.Where("date = ?", d).First(&existing).Error
			if err == nil {
				continue
			}
			if err := tx.Create(&model.TradeDay{Date: d}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *GormStore) MaxDate(ctx context.Context) (string, error) {
	var max string
	err := s.db.WithContext(ctx).Model(&model.TradeDay{}).
		Select("MAX(date)").Scan(&max).Error
	return max, err
}
