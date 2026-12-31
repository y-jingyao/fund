package handler

import (
	"net/http"

	"fundapp/internal/model"
	"fundapp/internal/service/holding"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type HoldingHandler struct {
	holdSvc *holding.Service
	db      *gorm.DB
}

func NewHoldingHandler(holdSvc *holding.Service, db *gorm.DB) *HoldingHandler {
	return &HoldingHandler{holdSvc: holdSvc, db: db}
}

func (h *HoldingHandler) List(c *gin.Context) {
	category := c.Query("category")
	includeZero := c.Query("include_zero") == "1" || c.Query("include_zero") == "true"
	items, err := h.holdSvc.ListHoldings(c.Request.Context(), category, includeZero)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *HoldingHandler) Get(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	item, err := h.holdSvc.HoldingForFund(c.Request.Context(), id)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, item)
}

// --- 初始持仓（已停用录入，仅保留查看与删除历史数据） ---

func (h *HoldingHandler) ListOpeningBalances(c *gin.Context) {
	var obs []model.OpeningBalance
	q := h.db.WithContext(c.Request.Context()).Order("fund_id, snapshot_date")
	if v := c.Query("fund_id"); v != "" {
		id, err := parseUint(v)
		if abortIfErr(c, err) {
			return
		}
		q = q.Where("fund_id = ?", id)
	}
	if err := q.Find(&obs).Error; abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, obs)
}

func (h *HoldingHandler) DeleteOpeningBalance(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	if err := h.db.WithContext(c.Request.Context()).Delete(&model.OpeningBalance{}, id).Error; abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Dashboard ---

func (h *HoldingHandler) DashboardSummary(c *gin.Context) {
	sum, err := h.holdSvc.DashboardSummary(c.Request.Context())
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, sum)
}

func (h *HoldingHandler) DashboardTrends(c *gin.Context) {
	days := 90
	if v := c.Query("days"); v != "" {
		if n, err := parseUint(v); err == nil && n > 0 && n <= 2000 {
			days = int(n)
		}
	}
	trends, err := h.holdSvc.DashboardTrends(c.Request.Context(), days)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, trends)
}

func (h *HoldingHandler) DashboardAllocation(c *gin.Context) {
	items, err := h.holdSvc.DashboardAllocation(c.Request.Context())
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, items)
}

func (h *HoldingHandler) DashboardCategoryTrends(c *gin.Context) {
	days := 120
	if v := c.Query("days"); v != "" {
		if n, err := parseUint(v); err == nil && n > 0 && n <= 2000 {
			days = int(n)
		}
	}
	trends, err := h.holdSvc.DashboardCategoryTrends(c.Request.Context(), days)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, trends)
}

func (h *HoldingHandler) DashboardFundTrends(c *gin.Context) {
	days := 120
	if v := c.Query("days"); v != "" {
		if n, err := parseUint(v); err == nil && n > 0 && n <= 2000 {
			days = int(n)
		}
	}
	trends, err := h.holdSvc.DashboardFundTrends(c.Request.Context(), days)
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, trends)
}
