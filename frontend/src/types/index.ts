export interface Fund {
  id: number;
  fund_code: string;
  fund_name: string;
  fund_company: string;
  fund_manager: string;
  fund_type: string;
  share_class: string;
  establish_date: string;
  benchmark: string;
  user_category: string;
  user_alias: string;
  remark: string;
  dividend_method: string;
  special_rule: boolean;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface Transaction {
  id: number;
  fund_id: number;
  direction: "buy" | "sell";
  application_time: string;
  trade_date: string;
  nav_date: string;
  expected_confirm_date: string;
  actual_confirm_date: string;
  income_start_date: string;
  application_amount: string;
  redemption_shares: string;
  fee_amount: string;
  confirmed_nav: string;
  estimated_shares: string;
  confirmed_shares: string;
  confirmed_amount: string;
  status: "pending" | "processing" | "confirmed" | "cancelled";
  data_accuracy: "actual" | "estimated" | "pending";
  remark: string;
  created_at: string;
  updated_at: string;
}

export interface Holding {
  fund_id: number;
  fund_code: string;
  fund_name: string;
  user_alias: string;
  share_class: string;
  user_category: string;
  is_money_fund: boolean;
  latest_money_income: string;
  latest_seven_days: string;
  shares: string;
  avg_cost: string;
  cost_amount: string;
  latest_nav: string;
  latest_nav_date: string;
  market_value: string;
  holding_income: string;
  realized_income: string;
  dividend_income: string;
  total_income: string;
  holding_return_rate: string | null;
  data_incomplete: boolean;
}

export interface DashboardSummary {
  total_assets: string;
  total_income: string;
  today_income: string;
  total_return_rate: string | null;
  invested_cost: string;
  realized_income: string;
  dividend_income: string;
  latest_nav_date: string;
  data_incomplete: boolean;
}

export interface TrendPoint {
  date: string;
  total_value: string;
  income: string;
  cum_income: string;
}

export interface AllocationItem {
  category: string;
  value: string;
  percent: string;
}

export interface CategoryTrendValue {
  value: string;
  income: string;
  cum_income: string;
}

export interface CategoryTrends {
  dates: string[];
  categories: Record<string, CategoryTrendValue[]>;
  total: CategoryTrendValue[];
}

export interface FundTrends {
  dates: string[];
  funds: Record<string, CategoryTrendValue[]>;
}

export interface FundNav {
  id: number;
  fund_id: number;
  nav_date: string;
  unit_nav: string;
  accumulated_nav: string;
  daily_growth: string;
  nav_type: string;
}

export interface FundDividend {
  id: number;
  fund_id: number;
  record_date: string;
  ex_date: string;
  payment_date: string;
  dividend_per_share: string;
  dividend_method: string;
}

export interface OpeningBalance {
  id: number;
  fund_id: number;
  snapshot_date: string;
  shares: string;
  cost_amount: string;
  data_accuracy: string;
  remark: string;
}

export interface SyncStatus {
  key: string;
  value: string;
  updated_at: string;
}

// 同步任务执行日志（历史记录）
export interface SyncLogItem {
  id: number;
  task: string;
  message: string;
  failed: boolean;
  created_at: string;
}

export interface SyncLogPage {
  items: SyncLogItem[];
  total: number;
}

// 接口访问日志
export interface AccessLogItem {
  id: number;
  method: string;
  path: string;
  status: number;
  latency_ms: number;
  ip: string;
  created_at: string;
}

// 系统操作日志
export interface SystemLogItem {
  id: number;
  category: string;
  message: string;
  created_at: string;
}

export interface Paged<T> {
  items: T[];
  total: number;
}

export const SYSTEM_LOG_CATEGORIES: Record<string, string> = {
  auth: "账号",
  settings: "设置",
  update: "更新",
  system: "系统",
};

export const SYNC_TASK_LABELS: Record<string, string> = {
  nav: "正式净值同步",
  dividend: "分红数据同步",
  profile: "基金资料更新",
  calendar: "交易日历同步",
  missing: "净值缺失检查",
  backup: "数据库备份",
  all: "全部同步",
};

// 定时任务（time 为每日 HH:mm 北京时间；非每日型任务 time 为原始 cron 表达式）
export interface CronTask {
  name: string;
  label: string;
  time: string;
  spec: string;
}

// 版本与在线更新信息
export interface VersionInfo {
  current: string;
  latest: string;
  has_update: boolean;
  configured: boolean;
  repo: string;
  release_notes: string;
  published_at: string;
  asset_size: number;
  check_error?: string;
}

export const CATEGORY_LABELS: Record<string, string> = {
  money: "货币型",
  bond: "债券型",
  hybrid: "混合型",
  stock: "股票型",
};

export const TX_STATUS_LABELS: Record<string, string> = {
  pending: "待净值",
  processing: "待确认",
  confirmed: "已确认",
  cancelled: "已撤销",
};

export const ACCURACY_LABELS: Record<string, string> = {
  actual: "实际",
  estimated: "估算",
  pending: "待数据",
};
