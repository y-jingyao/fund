import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import type { LineSeriesOption } from "echarts";
import { api } from "../../api/client";
import {
  CATEGORY_LABELS,
  CategoryTrends,
  DASH_CHART_KEYS,
  DashboardSettings,
  DashboardSummary,
  Holding,
  Transaction,
  TX_STATUS_LABELS,
} from "../../types";
import { Card } from "../../components/ui/Card";
import { Chart } from "../../components/Chart";
import { fmtMoney, fmtSignedMoney, fmtPercent, isNegative, isPositive } from "../../utils/format";

// 四类分组固定配色
const CATEGORY_COLORS: Record<string, string> = {
  money: "#16a34a",
  bond: "#2563eb",
  hybrid: "#f59e0b",
  stock: "#dc2626",
};
const TOTAL_COLOR = "#334155";

type GroupMode = "daily" | "cum" | "value";

export default function DashboardPage() {
  const [summary, setSummary] = useState<DashboardSummary | null>(null);
  const [trends, setTrends] = useState<{ date: string; total_value: string; income: string; cum_income: string }[]>([]);
  const [catTrends, setCatTrends] = useState<CategoryTrends | null>(null);
  const [holdings, setHoldings] = useState<Holding[]>([]);
  const [recentTx, setRecentTx] = useState<Transaction[]>([]);
  const [settings, setSettings] = useState<DashboardSettings>({});
  const [groupMode, setGroupMode] = useState<GroupMode>("daily");
  const [error, setError] = useState("");

  useEffect(() => {
    loadAll().catch((e) => setError(e.message));
  }, []);

  async function loadAll() {
    const [s, t, ct, h, tx, st] = await Promise.all([
      api.get<DashboardSummary>("/api/dashboard/summary"),
      api.get<{ date: string; total_value: string; income: string; cum_income: string }[]>(
        "/api/dashboard/trends?days=120"
      ),
      api.get<CategoryTrends>("/api/dashboard/category-trends?days=120"),
      api.get<Holding[]>("/api/holdings"),
      api.get<Transaction[]>("/api/transactions"),
      api.get<DashboardSettings>("/api/settings/dashboard"),
    ]);
    setSummary(s);
    setTrends(t);
    setCatTrends(ct);
    setHoldings(h.filter((x) => Number(x.shares) > 0 || Number(x.realized_income) !== 0));
    setRecentTx(tx.slice(0, 8));
    setSettings(st);
  }

  const chartOn = (key: string) => settings[key] !== "0"; // 默认开
  const mergeValue = settings[DASH_CHART_KEYS.mergeValueGroup] === "1";
  const categories = useMemo(
    () => (catTrends ? Object.keys(catTrends.categories) : []),
    [catTrends]
  );

  if (error) return <div className="text-red-600">{error}</div>;
  if (!summary || !catTrends) return <div className="text-slate-500">加载中...</div>;

  const statCards = [
    { label: "投资总额", value: fmtMoney(summary.total_assets), cls: "" },
    {
      label: "累计收益",
      value: fmtSignedMoney(summary.total_income),
      cls: isNegative(summary.total_income) ? "text-loss" : "text-profit",
    },
    {
      label: `最新净值日收益 (${summary.latest_nav_date || "无数据"})`,
      value: fmtSignedMoney(summary.today_income),
      cls: isNegative(summary.today_income) ? "text-loss" : "text-profit",
    },
    { label: "总收益率", value: fmtPercent(summary.total_return_rate), cls: "" },
  ];

  const catLabel = (c: string) => CATEGORY_LABELS[c] || c;

  // 分组图表：每日收益 / 累计收益 / 金额（金额模式可并入投资总额线）
  const groupSeries = () => {
    const pick = (v: { value: string; income: string; cum_income: string } | undefined) => {
      if (!v) return null;
      if (groupMode === "daily") return Number(v.income);
      if (groupMode === "cum") return Number(v.cum_income);
      return Number(v.value);
    };
    const series: LineSeriesOption[] = categories.map((cat) => ({
      name: catLabel(cat),
      type: "line" as const,
      data: catTrends.categories[cat].map(pick),
      showSymbol: false,
      connectNulls: true,
      itemStyle: { color: CATEGORY_COLORS[cat] || "#64748b" },
    }));
    if (groupMode === "value" && mergeValue) {
      series.push({
        name: "投资总额",
        type: "line" as const,
        data: catTrends.total.map(pick),
        showSymbol: false,
        connectNulls: true,
        itemStyle: { color: TOTAL_COLOR },
        lineStyle: { width: 3 },
      });
    }
    return series;
  };

  return (
    <div className="space-y-6">
      <h1 className="text-xl font-bold">总览</h1>
      {summary.data_incomplete && (
        <div className="rounded-md bg-amber-50 p-3 text-sm text-amber-700">
          部分基金缺少正式净值，收益数据不完整。请前往"同步"页面补齐。
        </div>
      )}
      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        {statCards.map((c) => (
          <Card key={c.label}>
            <div className="text-xs text-slate-500">{c.label}</div>
            <div className={`mt-1 text-2xl font-semibold ${c.cls}`}>{c.value}</div>
          </Card>
        ))}
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        {chartOn(DASH_CHART_KEYS.value) && !mergeValue && (
          <Card>
            <h3 className="mb-2 text-sm font-medium">投资总额趋势</h3>
            <Chart
              option={{
                tooltip: { trigger: "axis" },
                xAxis: { type: "category", data: trends.map((t) => t.date) },
                yAxis: { type: "value", scale: true },
                grid: { left: 60, right: 20, top: 20, bottom: 30 },
                series: [
                  {
                    type: "line",
                    data: trends.map((t) => Number(t.total_value)),
                    showSymbol: false,
                    areaStyle: { opacity: 0.1 },
                  },
                ],
              }}
            />
          </Card>
        )}
        {chartOn(DASH_CHART_KEYS.cumIncome) && (
          <Card>
            <h3 className="mb-2 text-sm font-medium">收益趋势（累计）</h3>
            <Chart
              option={{
                tooltip: { trigger: "axis" },
                xAxis: { type: "category", data: trends.map((t) => t.date) },
                yAxis: { type: "value", scale: true },
                grid: { left: 60, right: 20, top: 20, bottom: 30 },
                series: [
                  {
                    type: "line",
                    data: trends.map((t) => Number(t.cum_income)),
                    showSymbol: false,
                    itemStyle: { color: "#dc2626" },
                  },
                ],
              }}
            />
          </Card>
        )}
        {chartOn(DASH_CHART_KEYS.dailyIncome) && (
          <Card>
            <h3 className="mb-2 text-sm font-medium">每日收益</h3>
            <Chart
              option={{
                tooltip: { trigger: "axis" },
                xAxis: { type: "category", data: trends.map((t) => t.date) },
                yAxis: { type: "value", scale: true },
                grid: { left: 60, right: 20, top: 20, bottom: 30 },
                series: [
                  {
                    type: "bar",
                    data: trends.map((t) => ({
                      value: Number(t.income),
                      itemStyle: { color: Number(t.income) >= 0 ? "#16a34a" : "#dc2626" },
                    })),
                  },
                ],
              }}
            />
          </Card>
        )}
        {chartOn(DASH_CHART_KEYS.group) && (
          <Card>
            <div className="mb-2 flex items-center justify-between">
              <h3 className="text-sm font-medium">分组图表</h3>
              <div className="flex gap-1 text-xs">
                {(
                  [
                    ["daily", "每日收益"],
                    ["cum", "累计收益"],
                    ["value", mergeValue ? "金额（含总额）" : "金额"],
                  ] as [GroupMode, string][]
                ).map(([m, label]) => (
                  <button
                    key={m}
                    onClick={() => setGroupMode(m)}
                    className={`rounded px-2 py-1 ${
                      groupMode === m
                        ? "bg-slate-800 text-white dark:bg-slate-200 dark:text-slate-900"
                        : "bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300"
                    }`}
                  >
                    {label}
                  </button>
                ))}
              </div>
            </div>
            <Chart
              option={{
                tooltip: { trigger: "axis" },
                legend: { top: 0 },
                xAxis: { type: "category", data: catTrends.dates },
                yAxis: { type: "value", scale: true },
                grid: { left: 60, right: 20, top: 30, bottom: 30 },
                series: groupSeries(),
              }}
            />
          </Card>
        )}
        {chartOn(DASH_CHART_KEYS.allocation) && (
          <Card>
            <h3 className="mb-2 text-sm font-medium">四类基金分布（金额与占比，随日期变化）</h3>
            <Chart
              option={{
                tooltip: {
                  trigger: "axis",
                  formatter: (params) => {
                    const items = (Array.isArray(params) ? params : [params]) as {
                      marker?: string;
                      seriesName?: string;
                      value?: unknown;
                      axisValue?: string;
                      name?: string;
                    }[];
                    const total = items.reduce((s, p) => s + (Number(p.value) || 0), 0);
                    const lines = items.map((p) => {
                      const v = Number(p.value) || 0;
                      const pct = total > 0 ? ((v / total) * 100).toFixed(1) : "0.0";
                      return `${p.marker ?? ""} ${p.seriesName ?? ""}: ${fmtMoney(v)} (${pct}%)`;
                    });
                    return [items[0]?.axisValue ?? items[0]?.name ?? "", ...lines].join("<br/>");
                  },
                },
                legend: { top: 0 },
                xAxis: { type: "category", data: catTrends.dates },
                yAxis: { type: "value", scale: true },
                grid: { left: 60, right: 20, top: 30, bottom: 30 },
                series: categories.map((cat) => ({
                  name: catLabel(cat),
                  type: "line" as const,
                  stack: "total",
                  areaStyle: { opacity: 0.5 },
                  showSymbol: false,
                  connectNulls: true,
                  data: catTrends.categories[cat].map((v) => (v ? Number(v.value) : null)),
                  itemStyle: { color: CATEGORY_COLORS[cat] || "#64748b" },
                })),
              }}
            />
          </Card>
        )}
        {chartOn(DASH_CHART_KEYS.fundBar) && (
          <Card>
            <h3 className="mb-2 text-sm font-medium">基金配置比例</h3>
            <Chart
              option={{
                tooltip: {},
                xAxis: { type: "category", data: holdings.filter((h) => Number(h.market_value) > 0).map((h) => h.user_alias || h.fund_name) },
                yAxis: { type: "value" },
                grid: { left: 60, right: 20, top: 20, bottom: 60 },
                series: [
                  {
                    type: "bar",
                    data: holdings.filter((h) => Number(h.market_value) > 0).map((h) => Number(h.market_value)),
                    itemStyle: { color: "#334155" },
                  },
                ],
              }}
              height={240}
            />
          </Card>
        )}
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <h3 className="mb-2 text-sm font-medium">持仓</h3>
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b text-left text-xs text-slate-500">
                <th className="py-1">基金</th>
                <th className="text-right">市值</th>
                <th className="text-right">累计收益</th>
              </tr>
            </thead>
            <tbody>
              {holdings.map((h) => (
                <tr key={h.fund_id} className="border-b border-slate-100 dark:border-slate-800">
                  <td className="py-1.5">
                    <Link to={`/funds/${h.fund_id}`} className="hover:underline">
                      {h.user_alias || h.fund_name}
                    </Link>
                  </td>
                  <td className="text-right">{fmtMoney(h.market_value)}</td>
                  <td
                    className={`text-right ${
                      isNegative(h.total_income) ? "text-loss" : isPositive(h.total_income) ? "text-profit" : ""
                    }`}
                  >
                    {fmtSignedMoney(h.total_income)}
                  </td>
                </tr>
              ))}
              {holdings.length === 0 && (
                <tr>
                  <td colSpan={3} className="py-4 text-center text-slate-400">
                    暂无持仓，请先添加基金并录入交易
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </Card>
        <Card>
          <h3 className="mb-2 text-sm font-medium">最近交易</h3>
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b text-left text-xs text-slate-500">
                <th className="py-1">T 日</th>
                <th>方向</th>
                <th className="text-right">金额/份额</th>
                <th className="text-right">状态</th>
              </tr>
            </thead>
            <tbody>
              {recentTx.map((t) => (
                <tr key={t.id} className="border-b border-slate-100 dark:border-slate-800">
                  <td className="py-1.5">{t.trade_date}</td>
                  <td>{t.direction === "buy" ? "买入" : "卖出"}</td>
                  <td className="text-right">
                    {t.direction === "buy" ? fmtMoney(t.application_amount) : t.redemption_shares}
                  </td>
                  <td className="text-right">{TX_STATUS_LABELS[t.status]}</td>
                </tr>
              ))}
              {recentTx.length === 0 && (
                <tr>
                  <td colSpan={4} className="py-4 text-center text-slate-400">
                    暂无交易
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </Card>
      </div>
    </div>
  );
}
