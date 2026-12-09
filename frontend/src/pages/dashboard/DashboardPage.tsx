import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api/client";
import {
  AllocationItem,
  CATEGORY_LABELS,
  DashboardSummary,
  Holding,
  Transaction,
  TX_STATUS_LABELS,
} from "../../types";
import { Card } from "../../components/ui/Card";
import { Chart } from "../../components/Chart";
import { fmtMoney, fmtPercent, fmtSignedMoney, isNegative, isPositive } from "../../utils/format";

export default function DashboardPage() {
  const [summary, setSummary] = useState<DashboardSummary | null>(null);
  const [trends, setTrends] = useState<Awaited<ReturnType<typeof fetchTrends>>>([]);
  const [allocation, setAllocation] = useState<AllocationItem[]>([]);
  const [holdings, setHoldings] = useState<Holding[]>([]);
  const [recentTx, setRecentTx] = useState<Transaction[]>([]);
  const [error, setError] = useState("");

  useEffect(() => {
    loadAll().catch((e) => setError(e.message));
  }, []);

  async function loadAll() {
    const [s, t, a, h, tx] = await Promise.all([
      api.get<DashboardSummary>("/api/dashboard/summary"),
      fetchTrends(),
      api.get<AllocationItem[]>("/api/dashboard/allocation"),
      api.get<Holding[]>("/api/holdings"),
      api.get<Transaction[]>("/api/transactions"),
    ]);
    setSummary(s);
    setTrends(t);
    setAllocation(a);
    setHoldings(h.filter((x) => Number(x.shares) > 0 || Number(x.realized_income) !== 0));
    setRecentTx(tx.slice(0, 8));
  }

  async function fetchTrends() {
    return api.get<{ date: string; total_value: string; income: string; cum_income: string }[]>(
      "/api/dashboard/trends?days=120"
    );
  }

  if (error) return <div className="text-red-600">{error}</div>;
  if (!summary) return <div className="text-slate-500">加载中...</div>;

  const statCards = [
    { label: "总资产", value: fmtMoney(summary.total_assets), cls: "" },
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
        <Card>
          <h3 className="mb-2 text-sm font-medium">总资产趋势</h3>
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
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card>
          <h3 className="mb-2 text-sm font-medium">四类基金资产分布</h3>
          <Chart
            option={{
              tooltip: { trigger: "item" },
              series: [
                {
                  type: "pie",
                  radius: ["40%", "70%"],
                  data: allocation.map((a) => ({
                    name: CATEGORY_LABELS[a.category] || a.category,
                    value: Number(a.value),
                  })),
                },
              ],
            }}
            height={240}
          />
        </Card>
        <Card className="lg:col-span-2">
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
