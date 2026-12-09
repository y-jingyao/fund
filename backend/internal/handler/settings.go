package handler

import (
	"net/http"

	"fundapp/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 总览图表设置项（值 "1" 开启 / "0" 关闭）。
const (
	SettingDashChartValue      = "dashboard:chart:value"       // 投资总额趋势
	SettingDashChartCumIncome  = "dashboard:chart:cum_income"  // 累计收益趋势
	SettingDashChartDailyIncome = "dashboard:chart:daily_income" // 每日收益
	SettingDashChartGroup      = "dashboard:chart:group"       // 分组图表
	SettingDashChartAllocation = "dashboard:chart:allocation"  // 四类基金分布
	SettingDashChartFundBar    = "dashboard:chart:fund_bar"    // 基金配置比例
	SettingDashMergeValueGroup = "dashboard:merge_value_group" // 投资总额并入分组金额图
)

// dashboardSettingDefaults 各设置项默认值。
var dashboardSettingDefaults = map[string]string{
	SettingDashChartValue:       "1",
	SettingDashChartCumIncome:   "1",
	SettingDashChartDailyIncome: "1",
	SettingDashChartGroup:       "1",
	SettingDashChartAllocation:  "1",
	SettingDashChartFundBar:     "1",
	SettingDashMergeValueGroup:  "0",
}

type SettingsHandler struct {
	db *gorm.DB
}

func NewSettingsHandler(db *gorm.DB) *SettingsHandler {
	return &SettingsHandler{db: db}
}

// GetDashboard 返回总览图表设置（未设置的项返回默认值）。
func (h *SettingsHandler) GetDashboard(c *gin.Context) {
	var rows []model.AppSetting
	if err := h.db.WithContext(c.Request.Context()).
		Where("setting_key LIKE ?", "dashboard:%").Find(&rows).Error; abortIfErr(c, err) {
		return
	}
	out := map[string]string{}
	for k, v := range dashboardSettingDefaults {
		out[k] = v
	}
	for _, r := range rows {
		if _, ok := dashboardSettingDefaults[r.SettingKey]; ok {
			out[r.SettingKey] = r.SettingValue
		}
	}
	c.JSON(http.StatusOK, out)
}

// UpdateDashboard 更新总览图表设置（仅接受已知的 dashboard: 前缀键，值为 "0"/"1"）。
func (h *SettingsHandler) UpdateDashboard(c *gin.Context) {
	var req map[string]string
	if err := c.ShouldBindJSON(&req); err != nil {
		errorResponse(c, http.StatusBadRequest, err)
		return
	}
	ctx := c.Request.Context()
	err := h.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for k, v := range req {
			if _, ok := dashboardSettingDefaults[k]; !ok {
				continue // 忽略未知键
			}
			if v != "0" && v != "1" {
				continue
			}
			var st model.AppSetting
			err := tx.Where("setting_key = ?", k).First(&st).Error
			if err == nil {
				if err := tx.Model(&st).Update("setting_value", v).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Create(&model.AppSetting{SettingKey: k, SettingValue: v}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if abortIfErr(c, err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
