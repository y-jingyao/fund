// 金额/份额/百分比展示格式化（仅展示层，核心计算在后端完成）。
import type { Transaction } from "../types";

export function fmtMoney(v: string | number | null | undefined, digits = 2): string {
  if (v === null || v === undefined || v === "") return "—";
  const n = typeof v === "string" ? Number(v) : v;
  if (Number.isNaN(n)) return "—";
  return n.toLocaleString("zh-CN", {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  });
}

export function fmtShares(v: string | number | null | undefined): string {
  return fmtMoney(v, 2);
}

export function fmtNav(v: string | number | null | undefined): string {
  return fmtMoney(v, 4);
}

export function fmtPercent(v: string | number | null | undefined): string {
  if (v === null || v === undefined || v === "") return "—";
  const n = typeof v === "string" ? Number(v) : v;
  if (Number.isNaN(n)) return "—";
  return `${n >= 0 ? "+" : ""}${n.toFixed(2)}%`;
}

export function fmtSignedMoney(v: string | number | null | undefined): string {
  if (v === null || v === undefined || v === "") return "—";
  const n = typeof v === "string" ? Number(v) : v;
  if (Number.isNaN(n)) return "—";
  return `${n >= 0 ? "+" : ""}${fmtMoney(n)}`;
}

export function isNegative(v: string | number | null | undefined): boolean {
  if (v === null || v === undefined || v === "") return false;
  const n = typeof v === "string" ? Number(v) : v;
  return !Number.isNaN(n) && n < 0;
}

export function isPositive(v: string | number | null | undefined): boolean {
  if (v === null || v === undefined || v === "") return false;
  const n = typeof v === "string" ? Number(v) : v;
  return !Number.isNaN(n) && n > 0;
}

// 格式化时间为本地显示 "YYYY-MM-DD HH:mm"
export function fmtDateTime(v: string | null | undefined): string {
  if (!v) return "—";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return v;
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// 本地时间（Asia/Shanghai）datetime-local 输入值
export function nowLocalInput(): string {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}T${pad(now.getHours())}:${pad(now.getMinutes())}`;
}

// 交易「金额 / 份额」合并展示（买卖记录共用）：买入金额 / 确认份额；卖出确认金额 / 卖出份额
export function fmtTxAmountShares(t: Transaction): string {
  const amount =
    t.direction === "buy"
      ? fmtMoney(t.application_amount)
      : t.confirmed_amount
        ? fmtMoney(t.confirmed_amount)
        : "待净值";
  const shares =
    t.direction === "buy"
      ? t.confirmed_shares
        ? fmtShares(t.confirmed_shares)
        : t.estimated_shares
          ? fmtShares(t.estimated_shares)
          : "待净值"
      : fmtShares(t.redemption_shares);
  return `${amount} / ${shares}`;
}

// 将 RFC3339 时间转为 datetime-local 输入值（本地时区）
export function toLocalInput(v: string): string {
  if (!v) return "";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// 将 datetime-local 值转为带时区的 RFC3339（按本地时区）
export function localInputToRFC3339(v: string): string {
  const d = new Date(v);
  return d.toISOString();
}
