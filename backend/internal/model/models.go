package model

import (
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// 常量定义。官方类型 fund_type 存原始字符串；用户分类 user_category 固定四种。
const (
	// 用户统计分类
	CategoryMoney  = "money"
	CategoryBond   = "bond"
	CategoryHybrid = "hybrid"
	CategoryStock  = "stock"

	// 基金状态
	FundStatusActive   = "active"
	FundStatusArchived = "archived"

	// 份额类别
	ShareClassA = "A"
	ShareClassB = "B"
	ShareClassC = "C"

	// 净值类型
	NavTypeOfficial = "official" // 正式净值
	NavTypeEstimate = "estimate" // 盘中估值（V1 不采集，仅保留类型位）
	NavTypeMoney    = "money"    // 货币基金：unit_nav 恒为 1，daily_growth 存万份收益，accumulated_nav 存七日年化

	// 交易方向
	DirectionBuy  = "buy"
	DirectionSell = "sell"

	// 交易状态
	TxStatusPending    = "pending"    // 等待 T 日净值
	TxStatusProcessing = "processing" // 已有估算份额，等待确认
	TxStatusConfirmed  = "confirmed"  // 已确认
	TxStatusCancelled  = "cancelled"  // 已撤销

	// 数据准确性（与交易状态分开）
	AccuracyActual    = "actual"    // 实际确认数据
	AccuracyEstimated = "estimated" // 系统估算
	AccuracyPending   = "pending"   // 等待数据

	// 分红方式
	DividendCash          = "cash"     // 现金分红
	DividendReinvest      = "reinvest" // 红利再投资
	DividendMethodUnknown = "unknown"
)

// Decimal SQLite 中以 TEXT 存储，保证精度。
type Decimal struct {
	decimal.Decimal
}

func NewDecimal(s string) Decimal {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return Decimal{decimal.Zero}
	}
	return Decimal{d}
}

func (d Decimal) Value() string { return d.String() }

// Fund 基金档案（表 funds）。
type Fund struct {
	ID             uint       `gorm:"primaryKey" json:"id"`
	FundCode       string     `gorm:"uniqueIndex;size:10;not null" json:"fund_code"`
	FundName       string     `gorm:"not null" json:"fund_name"`
	FundCompany    string     `json:"fund_company"`
	FundManager    string     `json:"fund_manager"`
	FundType       string     `json:"fund_type"`                     // 官方类型，只读
	ShareClass     string     `gorm:"size:4" json:"share_class"`     // B / C
	EstablishDate  string     `gorm:"size:10" json:"establish_date"` // YYYY-MM-DD
	Benchmark      string     `json:"benchmark"`
	UserCategory   string     `gorm:"size:16;not null;default:'hybrid'" json:"user_category"` // money/bond/hybrid/stock
	UserAlias      string     `json:"user_alias"`
	Remark         string     `json:"remark"`
	DividendMethod string     `gorm:"size:16;not null;default:'cash'" json:"dividend_method"` // cash / reinvest（用户选择的分红方式）
	SpecialRule    bool       `gorm:"not null;default:false" json:"special_rule"`             // 货币/QDII 等特殊规则待处理
	Status         string     `gorm:"size:16;not null;default:'active'" json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	DeletedAt      *time.Time `gorm:"index" json:"-"` // 归档使用 Status；DeletedAt 仅防误删
}

// FundNav 基金净值（表 fund_navs）。金额字段 TEXT 存储保证精度。
type FundNav struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	FundID         uint      `gorm:"not null;uniqueIndex:idx_fund_nav_unique" json:"fund_id"`
	NavDate        string    `gorm:"size:10;not null;uniqueIndex:idx_fund_nav_unique" json:"nav_date"` // YYYY-MM-DD
	UnitNav        string    `gorm:"not null" json:"unit_nav"`
	AccumulatedNav string    `json:"accumulated_nav"`
	DailyGrowth    string    `json:"daily_growth"` // 百分比数值字符串，可空
	NavType        string    `gorm:"size:16;not null;uniqueIndex:idx_fund_nav_unique" json:"nav_type"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (n FundNav) UnitNavDec() decimal.Decimal {
	d, _ := decimal.NewFromString(n.UnitNav)
	return d
}

// IsMoneyFund 判断是否为货币基金（官方类型含"货币"或用户分类为货币型）。
func (f Fund) IsMoneyFund() bool {
	return f.UserCategory == CategoryMoney || strings.Contains(f.FundType, "货币")
}

// Transaction 交易记录（表 transactions）。
type Transaction struct {
	ID                  uint       `gorm:"primaryKey" json:"id"`
	FundID              uint       `gorm:"not null;index" json:"fund_id"`
	Direction           string     `gorm:"size:8;not null" json:"direction"` // buy / sell
	ApplicationTime     time.Time  `gorm:"not null" json:"application_time"`
	TradeDate           string     `gorm:"size:10;not null" json:"trade_date"` // T 日
	NavDate             string     `gorm:"size:10" json:"nav_date"`            // 实际使用净值日期（通常=T日）
	ExpectedConfirmDate string     `gorm:"size:10" json:"expected_confirm_date"`
	ActualConfirmDate   string     `gorm:"size:10" json:"actual_confirm_date"`
	IncomeStartDate     string     `gorm:"size:10" json:"income_start_date"` // 收益起算日（=确认日）
	ApplicationAmount   string     `json:"application_amount"`               // 买入金额（含申购费，总投入）
	RedemptionShares    string     `json:"redemption_shares"`                // 卖出份额
	FeeAmount           string     `json:"fee_amount"`                       // 手动填写的申购费/赎回费（金额）
	ConfirmedNav        string     `json:"confirmed_nav"`                    // 确认的 T 日净值
	EstimatedShares     string     `json:"estimated_shares"`                 // 预计份额（买入）或预计金额（卖出存 ConfirmedAmount）
	ConfirmedShares     string     `json:"confirmed_shares"`
	ConfirmedAmount     string     `json:"confirmed_amount"` // 卖出确认金额
	Status              string     `gorm:"size:16;not null;default:'pending'" json:"status"`
	DataAccuracy        string     `gorm:"size:16;not null;default:'pending'" json:"data_accuracy"`
	Remark              string     `json:"remark"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	DeletedAt           *time.Time `gorm:"index" json:"-"`
}

// OpeningBalance 初始持仓（表 opening_balances）。
type OpeningBalance struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	FundID       uint      `gorm:"not null;index" json:"fund_id"`
	SnapshotDate string    `gorm:"size:10;not null" json:"snapshot_date"`
	Shares       string    `gorm:"not null" json:"shares"`
	CostAmount   string    `gorm:"not null" json:"cost_amount"`
	DataAccuracy string    `gorm:"size:16;not null;default:'actual'" json:"data_accuracy"`
	Remark       string    `json:"remark"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// FundDividend 基金分红（表 fund_dividends）。
type FundDividend struct {
	ID               uint      `gorm:"primaryKey" json:"id"`
	FundID           uint      `gorm:"not null;uniqueIndex:idx_dividend_unique" json:"fund_id"`
	RecordDate       string    `gorm:"size:10;not null;uniqueIndex:idx_dividend_unique" json:"record_date"` // 权益登记日
	ExDate           string    `gorm:"size:10" json:"ex_date"`                                              // 除息日
	PaymentDate      string    `gorm:"size:10" json:"payment_date"`                                         // 发放日
	DividendPerShare string    `gorm:"not null" json:"dividend_per_share"`                                  // 每份分红
	DividendMethod   string    `gorm:"size:16;not null;default:'cash'" json:"dividend_method"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// AdminUser 管理员（表 admin_users）。
type AdminUser struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Username     string    `gorm:"uniqueIndex;not null" json:"username"`
	PasswordHash string    `gorm:"not null" json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// Session 登录会话（表 sessions）。Token 仅存哈希。
type Session struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	TokenHash   string    `gorm:"uniqueIndex;not null" json:"-"`
	AdminUserID uint      `gorm:"not null;index" json:"admin_user_id"`
	ExpiresAt   time.Time `gorm:"not null;index" json:"expires_at"`
	CreatedAt   time.Time `json:"created_at"`
}

// TradeDay A 股交易日（表 trade_days）。由上证指数日线数据自动同步，不人工维护。
type TradeDay struct {
	Date      string    `gorm:"primaryKey;size:10" json:"date"` // YYYY-MM-DD
	CreatedAt time.Time `json:"created_at"`
}

// AppSetting 系统设置（表 app_settings）。
type AppSetting struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	SettingKey   string    `gorm:"uniqueIndex;not null" json:"setting_key"`
	SettingValue string    `json:"setting_value"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// SyncState 同步状态存 app_settings，key 形如 sync:fund:{id} 或 sync:global。
const (
	SyncKeyFundNavPrefix = "sync:nav:"
	SyncKeyGlobalLast    = "sync:global:last"
	SyncKeyGlobalError   = "sync:global:error"
	SyncKeyCalendarRange = "calendar:range"
)

// SyncLog 同步任务执行日志（表 sync_logs）。每次执行追加一条，保留最近若干条供同步页查看历史。
type SyncLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Task      string    `gorm:"size:32;not null;index" json:"task"` // nav / dividend / profile / calendar / missing / backup
	Message   string    `gorm:"not null" json:"message"`
	Failed    bool      `gorm:"not null;default:false" json:"failed"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// AccessLog 接口访问日志（表 access_logs），记录每次 /api 请求，保留最近若干条。
type AccessLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Method    string    `gorm:"size:8;not null" json:"method"`
	Path      string    `gorm:"size:255;not null" json:"path"`
	Status    int       `gorm:"not null" json:"status"`
	LatencyMs int64     `gorm:"not null;default:0" json:"latency_ms"`
	IP        string    `gorm:"size:64" json:"ip"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}

// SystemLog 系统操作日志（表 system_logs）：登录/登出、账号与设置修改、在线更新、服务启动等。
type SystemLog struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Category  string    `gorm:"size:32;not null;index" json:"category"` // auth / settings / update / system
	Message   string    `gorm:"not null" json:"message"`
	CreatedAt time.Time `gorm:"index" json:"created_at"`
}
