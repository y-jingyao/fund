package handler

import (
	"errors"
	"net/http"

	"fundapp/internal/model"
	"fundapp/internal/service/holding"
	syncsvc "fundapp/internal/service/sync"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var errNotFound = errors.New("fund not found")

type NavHandler struct {
	db      *gorm.DB
	holdSvc *holding.Service
	syncSvc *syncsvc.Service
}

func NewNavHandler(db *gorm.DB, holdSvc *holding.Service, syncSvc *syncsvc.Service) *NavHandler {
	return &NavHandler{db: db, holdSvc: holdSvc, syncSvc: syncSvc}
}

// ListNavs 基金净值列表（普通基金为正式净值，货币基金为万份收益记录，日期升序）。
func (h *NavHandler) ListNavs(c *gin.Context) {
	fundID, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	var fund model.Fund
	if err := h.db.WithContext(c.Request.Context()).First(&fund, fundID).Error; err != nil {
		errorResponse(c, http.StatusNotFound, errNotFound)
		return
	}
	navType := model.NavTypeOfficial
	if fund.IsMoneyFund() {
		navType = model.NavTypeMoney
	}
	var navs []model.FundNav
	q := h.db.WithContext(c.Request.Context()).
		Where("fund_id = ? AND nav_type = ?", fundID, navType).
		Order("nav_date")
	if v := c.Query("from_date"); v != "" {
		q = q.Where("nav_date >= ?", v)
	}
	if v := c.Query("to_date"); v != "" {
		q = q.Where("nav_date <= ?", v)
	}
	if err := q.Find(&navs).Error; abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, navs)
}

// LatestNav 最新正式净值。
func (h *NavHandler) LatestNav(c *gin.Context) {
	fundID, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	nav, err := h.holdSvc.LatestNav(c.Request.Context(), fundID)
	if abortIfErr(c, err) {
		return
	}
	if nav == nil {
		c.JSON(http.StatusOK, gin.H{"nav": nil})
		return
	}
	c.JSON(http.StatusOK, nav)
}

// SyncNav 手动同步单只基金净值。
func (h *NavHandler) SyncNav(c *gin.Context) {
	fundID, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	if abortIfErr(c, h.syncSvc.SyncFundNavByUser(c.Request.Context(), fundID)) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Dividends 分红记录。
func (h *NavHandler) Dividends(c *gin.Context) {
	fundID, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	var divs []model.FundDividend
	if err := h.db.WithContext(c.Request.Context()).
		Where("fund_id = ?", fundID).Order("record_date DESC").Find(&divs).Error; abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, divs)
}
