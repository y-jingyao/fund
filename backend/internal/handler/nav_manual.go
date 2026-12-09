package handler

import (
	"fmt"
	"net/http"
	"time"

	"fundapp/internal/model"
	"fundapp/internal/service/holding"
	"fundapp/internal/service/transaction"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ManualNavHandler 手动净值录入（净值缺失时人工补齐）。
type ManualNavHandler struct {
	db    *gorm.DB
	txSvc *transaction.Service
}

func NewManualNavHandler(db *gorm.DB, hold *holding.Service, txSvc *transaction.Service) *ManualNavHandler {
	return &ManualNavHandler{db: db, txSvc: txSvc}
}

type manualNavRequest struct {
	NavDate     string `json:"nav_date" binding:"required"`
	UnitNav     string `json:"unit_nav"`      // 普通基金：单位净值；货币基金忽略（恒为 1）
	MoneyIncome string `json:"money_income"`  // 货币基金：万份收益
	SevenDays   string `json:"seven_days"`    // 货币基金：七日年化%（可选）
}

// Create 手动录入净值（幂等 upsert），并自动补齐待净值交易。
func (h *ManualNavHandler) Create(c *gin.Context) {
	fundID, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	var req manualNavRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	if _, err := time.ParseInLocation("2006-01-02", req.NavDate, time.UTC); err != nil {
		errorResponse(c, http.StatusBadRequest, fmt.Errorf("净值日期格式应为 YYYY-MM-DD"))
		return
	}

	var fund model.Fund
	if err := h.db.WithContext(c.Request.Context()).First(&fund, fundID).Error; err != nil {
		errorResponse(c, http.StatusNotFound, fmt.Errorf("基金不存在"))
		return
	}

	nav := model.FundNav{FundID: fund.ID, NavDate: req.NavDate}
	if fund.IsMoneyFund() {
		income, err := decimal.NewFromString(req.MoneyIncome)
		if err != nil || income.IsNegative() {
			errorResponse(c, http.StatusBadRequest, fmt.Errorf("万份收益格式错误"))
			return
		}
		nav.NavType = model.NavTypeMoney
		nav.UnitNav = "1"
		nav.DailyGrowth = income.String()
		if req.SevenDays != "" {
			sd, err := decimal.NewFromString(req.SevenDays)
			if err != nil {
				errorResponse(c, http.StatusBadRequest, fmt.Errorf("七日年化格式错误"))
				return
			}
			nav.AccumulatedNav = sd.String()
		}
	} else {
		unit, err := decimal.NewFromString(req.UnitNav)
		if err != nil || !unit.IsPositive() {
			errorResponse(c, http.StatusBadRequest, fmt.Errorf("单位净值必须为正数"))
			return
		}
		nav.NavType = model.NavTypeOfficial
		nav.UnitNav = unit.String()
	}

	ctx := c.Request.Context()
	err = h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing model.FundNav
		err := tx.Where("fund_id = ? AND nav_date = ? AND nav_type = ?", fundID, req.NavDate, nav.NavType).
			First(&existing).Error
		if err == nil {
			nav.ID = existing.ID
			nav.AccumulatedNav = mergeIfEmpty(nav.AccumulatedNav, existing.AccumulatedNav)
			nav.DailyGrowth = mergeIfEmpty(nav.DailyGrowth, existing.DailyGrowth)
			return tx.Save(&nav).Error
		}
		return tx.Create(&nav).Error
	})
	if abortIfErr(c, err) {
		return
	}
	// 补齐待净值交易
	_, _ = h.txSvc.FillMissingNav(ctx, fundID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func mergeIfEmpty(v, fallback string) string {
	if v == "" || v == "0" {
		return fallback
	}
	return v
}
