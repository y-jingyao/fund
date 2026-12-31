import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api/client";
import { CATEGORY_LABELS, Holding } from "../../types";
import { Card } from "../../components/ui/Card";
import { Select } from "../../components/ui/Input";
import { fmtMoney, fmtNav, fmtPercent, fmtShares, fmtSignedMoney, isNegative, isPositive } from "../../utils/format";

export default function HoldingsPage() {
  const [holdings, setHoldings] = useState<Holding[]>([]);
  const [category, setCategory] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    const params = new URLSearchParams({ include_zero: "1" });
    if (category) params.set("category", category);
    api
      .get<Holding[]>(`/api/holdings?${params}`)
      .then(setHoldings)
      .catch((e) => setError(e.message));
  }, [category]);

  const incomeCls = (v: string) =>
    isNegative(v) ? "text-loss" : isPositive(v) ? "text-profit" : "";

  // 持仓 > 0 的在前，持仓为 0（已清仓）的单独一张表放在最后
  const active = holdings.filter((h) => Number(h.shares) > 0);
  const closed = holdings.filter((h) => Number(h.shares) <= 0);

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">持仓</h1>
        <Select value={category} onChange={(e) => setCategory(e.target.value)} className="max-w-40">
          <option value="">全部分类</option>
          {Object.entries(CATEGORY_LABELS).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
      </div>
      {error && <div className="text-sm text-red-600">{error}</div>}
      <Card className="overflow-x-auto">
        <table className="w-full min-w-[1000px] text-sm">
          <thead>
            <tr className="border-b text-left text-xs text-slate-500">
              <th className="py-2">基金</th>
              <th>代码</th>
              <th>类别</th>
              <th className="text-right">当前份额</th>
              <th className="text-right">平均成本</th>
              <th className="text-right">最新净值</th>
              <th className="text-right">当前市值</th>
              <th className="text-right" title="当前持仓的浮动盈亏 = 当前市值 − 剩余持仓成本（货币基金为累计万份收益收入）">
                持有收益
              </th>
              <th className="text-right" title="已卖出部分的落袋盈亏 = 卖出到账金额 − 卖出份额对应成本">
                已实现收益
              </th>
              <th className="text-right" title="该基金累计总盈亏 = 持有收益 + 已实现收益 + 现金分红收益">
                累计收益
              </th>
              <th className="text-right" title="持有收益率 = 持有收益 ÷ 持仓成本">
                收益率
              </th>
            </tr>
          </thead>
          <tbody>
            {active.map((h) => (
              <tr key={h.fund_id} className="border-b border-slate-100 dark:border-slate-800">
                <td className="py-2">
                  <Link to={`/funds/${h.fund_id}`} className="hover:underline">
                    {h.user_alias || h.fund_name}
                  </Link>
                  {h.data_incomplete && <span className="ml-1 text-xs text-amber-600">净值缺失</span>}
                </td>
                <td className="font-mono">{h.fund_code}</td>
                <td>{h.share_class}</td>
                <td className="text-right">{fmtShares(h.shares)}</td>
                <td className="text-right">{fmtNav(h.avg_cost)}</td>
                <td className="text-right">
                  {fmtNav(h.latest_nav)}
                  <div className="text-xs text-slate-400">{h.latest_nav_date}</div>
                  {h.is_money_fund && (
                    <div className="text-xs text-slate-400">
                      万份 {h.latest_money_income || "—"} · 七日 {h.latest_seven_days || "—"}%
                    </div>
                  )}
                </td>
                <td className="text-right">{fmtMoney(h.market_value)}</td>
                <td className={`text-right ${incomeCls(h.holding_income)}`}>{fmtSignedMoney(h.holding_income)}</td>
                <td className={`text-right ${incomeCls(h.realized_income)}`}>{fmtSignedMoney(h.realized_income)}</td>
                <td className={`text-right ${incomeCls(h.total_income)}`}>{fmtSignedMoney(h.total_income)}</td>
                <td className="text-right">{fmtPercent(h.holding_return_rate)}</td>
              </tr>
            ))}
            {active.length === 0 && (
              <tr>
                <td colSpan={11} className="py-8 text-center text-slate-400">
                  暂无持仓
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </Card>

      {closed.length > 0 && (
        <Card className="overflow-x-auto">
          <h3 className="mb-2 text-sm font-medium text-slate-500">持仓为 0 的基金（已清仓）</h3>
          <table className="w-full min-w-[820px] text-sm">
            <thead>
              <tr className="border-b text-left text-xs text-slate-500">
                <th className="py-2">基金</th>
                <th>代码</th>
                <th>类别</th>
                <th className="text-right">最新净值</th>
                <th className="text-right" title="已卖出部分的落袋盈亏 = 卖出到账金额 − 卖出份额对应成本">
                  已实现收益
                </th>
                <th className="text-right" title="该基金累计总盈亏 = 持有收益 + 已实现收益 + 现金分红收益">
                  累计收益
                </th>
              </tr>
            </thead>
            <tbody>
              {closed.map((h) => (
                <tr key={h.fund_id} className="border-b border-slate-100 dark:border-slate-800">
                  <td className="py-2">
                    <Link to={`/funds/${h.fund_id}`} className="hover:underline">
                      {h.user_alias || h.fund_name}
                    </Link>
                  </td>
                  <td className="font-mono">{h.fund_code}</td>
                  <td>{h.share_class}</td>
                  <td className="text-right">
                    {fmtNav(h.latest_nav)}
                    <div className="text-xs text-slate-400">{h.latest_nav_date}</div>
                  </td>
                  <td className={`text-right ${incomeCls(h.realized_income)}`}>{fmtSignedMoney(h.realized_income)}</td>
                  <td className={`text-right ${incomeCls(h.total_income)}`}>{fmtSignedMoney(h.total_income)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}
    </div>
  );
}
