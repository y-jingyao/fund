package handler

import (
	"fmt"
	"net/http"
	"time"

	"fundapp/internal/model"
	"fundapp/internal/service/holding"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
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
	items, err := h.holdSvc.ListHoldings(c.Request.Context(), category)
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

// --- 初始持仓 ---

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

type openingBalanceRequest struct {
	FundID       uint   `json:"fund_id" binding:"required"`
	SnapshotDate string `json:"snapshot_date" binding:"required"`
	Shares       string `json:"shares"`
	CostAmount   string `json:"cost_amount" binding:"required"`
	Remark       string `json:"remark"`
}

func (h *HoldingHandler) CreateOpeningBalance(c *gin.Context) {
	var req openingBalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	if _, err := time.ParseInLocation("2006-01-02", req.SnapshotDate, time.UTC); err != nil {
		errorResponse(c, http.StatusBadRequest, fmt.Errorf("snapshot_date 格式应为 YYYY-MM-DD"))
		return
	}
	cost, err := decimal.NewFromString(req.CostAmount)
	if err != nil || cost.IsNegative() {
		errorResponse(c, http.StatusBadRequest, fmt.Errorf("成本金额格式错误"))
		return
	}
	shares, err := decimal.NewFromString(req.Shares)
	if err != nil || shares.IsNegative() {
		errorResponse(c, http.StatusBadRequest, fmt.Errorf("份额格式错误"))
		return
	}
	// 用户只有投入金额无准确份额时，允许按基准日净值估算（标记为估算数据）
	accuracy := model.AccuracyActual
	if shares.IsZero() {
		nav, ok, err := h.holdSvc.OfficialNavAt(c.Request.Context(), req.FundID, req.SnapshotDate)
		if err != nil || !ok || nav.IsZero() {
			errorResponse(c, http.StatusBadRequest, fmt.Errorf("缺少份额且基准日净值不可用，无法估算，请先同步净值"))
			return
		}
		shares = cost.Div(nav)
		accuracy = model.AccuracyEstimated
	}
	ob := model.OpeningBalance{
		FundID: req.FundID, SnapshotDate: req.SnapshotDate,
		Shares: shares.String(), CostAmount: cost.String(),
		DataAccuracy: accuracy, Remark: req.Remark,
	}
	if err := h.db.WithContext(c.Request.Context()).Create(&ob).Error; abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusCreated, ob)
}

func (h *HoldingHandler) UpdateOpeningBalance(c *gin.Context) {
	id, err := parseID(c)
	if abortIfErr(c, err) {
		return
	}
	var req openingBalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	var ob model.OpeningBalance
	if err := h.db.WithContext(c.Request.Context()).First(&ob, id).Error; err != nil {
		errorResponse(c, http.StatusNotFound, fmt.Errorf("opening balance not found"))
		return
	}
	if _, err := time.ParseInLocation("2006-01-02", req.SnapshotDate, time.UTC); err != nil {
		errorResponse(c, http.StatusBadRequest, fmt.Errorf("snapshot_date 格式应为 YYYY-MM-DD"))
		return
	}
	cost, err := decimal.NewFromString(req.CostAmount)
	if err != nil || cost.IsNegative() {
		errorResponse(c, http.StatusBadRequest, fmt.Errorf("成本金额格式错误"))
		return
	}
	shares, err := decimal.NewFromString(req.Shares)
	if err != nil || shares.IsNegative() {
		errorResponse(c, http.StatusBadRequest, fmt.Errorf("份额格式错误"))
		return
	}
	ob.SnapshotDate = req.SnapshotDate
	ob.Shares = shares.String()
	ob.CostAmount = cost.String()
	ob.Remark = req.Remark
	if err := h.db.WithContext(c.Request.Context()).Save(&ob).Error; abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, ob)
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
