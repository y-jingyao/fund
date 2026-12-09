-- V1.0 SQLite 表结构（参考；运行时由 GORM AutoMigrate 创建，保持一致）
-- 金额/份额/净值一律 TEXT 存储（定点数字符串），禁止 REAL。
-- 所有日期统一 YYYY-MM-DD；时间统一 RFC3339（Asia/Shanghai 判定）。

CREATE TABLE IF NOT EXISTS funds (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    fund_code     TEXT NOT NULL,
    fund_name     TEXT NOT NULL,
    fund_company  TEXT NOT NULL DEFAULT '',
    fund_manager  TEXT NOT NULL DEFAULT '',
    fund_type     TEXT NOT NULL DEFAULT '',   -- 官方类型（只读）
    share_class   TEXT NOT NULL DEFAULT '',   -- B / C
    establish_date TEXT NOT NULL DEFAULT '',  -- YYYY-MM-DD
    benchmark     TEXT NOT NULL DEFAULT '',
    user_category TEXT NOT NULL DEFAULT 'hybrid', -- money/bond/hybrid/stock
    user_alias    TEXT NOT NULL DEFAULT '',
    remark        TEXT NOT NULL DEFAULT '',
    dividend_method TEXT NOT NULL DEFAULT 'cash', -- cash/reinvest（用户选择）
    special_rule  BOOLEAN NOT NULL DEFAULT 0, -- 货币/QDII 等特殊规则
    status        TEXT NOT NULL DEFAULT 'active', -- active/archived
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    deleted_at    DATETIME,
    UNIQUE (fund_code)
);

CREATE TABLE IF NOT EXISTS fund_navs (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    fund_id         INTEGER NOT NULL REFERENCES funds(id),
    nav_date        TEXT NOT NULL,              -- YYYY-MM-DD
    unit_nav        TEXT NOT NULL,              -- 定点数字符串
    accumulated_nav TEXT NOT NULL DEFAULT '',
    daily_growth    TEXT NOT NULL DEFAULT '',   -- 百分比数值
    nav_type        TEXT NOT NULL DEFAULT 'official', -- official / estimate
    created_at      DATETIME NOT NULL,
    updated_at      DATETIME NOT NULL,
    UNIQUE (fund_id, nav_date, nav_type)        -- 幂等约束
);
CREATE INDEX IF NOT EXISTS idx_nav_fund_date ON fund_navs (fund_id, nav_date);

CREATE TABLE IF NOT EXISTS transactions (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    fund_id              INTEGER NOT NULL REFERENCES funds(id),
    direction            TEXT NOT NULL,          -- buy / sell
    application_time     DATETIME NOT NULL,
    trade_date           TEXT NOT NULL,          -- T 日
    nav_date             TEXT NOT NULL DEFAULT '',
    expected_confirm_date TEXT NOT NULL DEFAULT '',
    actual_confirm_date  TEXT NOT NULL DEFAULT '',
    income_start_date    TEXT NOT NULL DEFAULT '',
    application_amount   TEXT NOT NULL DEFAULT '',
    redemption_shares    TEXT NOT NULL DEFAULT '',
    fee_amount           TEXT NOT NULL DEFAULT '',   -- 手动填写的申购/赎回费
    confirmed_nav        TEXT NOT NULL DEFAULT '',
    estimated_shares     TEXT NOT NULL DEFAULT '',
    confirmed_shares     TEXT NOT NULL DEFAULT '',
    confirmed_amount     TEXT NOT NULL DEFAULT '',
    status               TEXT NOT NULL DEFAULT 'pending',   -- pending/processing/confirmed/cancelled
    data_accuracy        TEXT NOT NULL DEFAULT 'pending',   -- actual/estimated/pending
    remark               TEXT NOT NULL DEFAULT '',
    created_at           DATETIME NOT NULL,
    updated_at           DATETIME NOT NULL,
    deleted_at           DATETIME
);
CREATE INDEX IF NOT EXISTS idx_tx_fund ON transactions (fund_id, trade_date);

CREATE TABLE IF NOT EXISTS opening_balances (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    fund_id       INTEGER NOT NULL REFERENCES funds(id),
    snapshot_date TEXT NOT NULL,
    shares        TEXT NOT NULL,
    cost_amount   TEXT NOT NULL,
    data_accuracy TEXT NOT NULL DEFAULT 'actual',
    remark        TEXT NOT NULL DEFAULT '',
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ob_fund ON opening_balances (fund_id);

CREATE TABLE IF NOT EXISTS fund_dividends (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    fund_id            INTEGER NOT NULL REFERENCES funds(id),
    record_date        TEXT NOT NULL,           -- 权益登记日
    ex_date            TEXT NOT NULL DEFAULT '',
    payment_date       TEXT NOT NULL DEFAULT '',
    dividend_per_share TEXT NOT NULL,
    dividend_method    TEXT NOT NULL DEFAULT 'cash',
    created_at         DATETIME NOT NULL,
    updated_at         DATETIME NOT NULL,
    UNIQUE (fund_id, record_date)
);

CREATE TABLE IF NOT EXISTS admin_users (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    username      TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    created_at    DATETIME NOT NULL,
    updated_at    DATETIME NOT NULL,
    UNIQUE (username)
);

CREATE TABLE IF NOT EXISTS sessions (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    token_hash   TEXT NOT NULL,
    admin_user_id INTEGER NOT NULL REFERENCES admin_users(id),
    expires_at   DATETIME NOT NULL,
    created_at   DATETIME NOT NULL,
    UNIQUE (token_hash)
);
CREATE INDEX IF NOT EXISTS idx_sessions_expiry ON sessions (expires_at);

CREATE TABLE IF NOT EXISTS trade_days (
    date       TEXT PRIMARY KEY,   -- YYYY-MM-DD，A 股实际交易日（上证指数日线自动同步）
    created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS app_settings (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    setting_key   TEXT NOT NULL,
    setting_value TEXT NOT NULL DEFAULT '',
    updated_at    DATETIME NOT NULL,
    UNIQUE (setting_key)
);
