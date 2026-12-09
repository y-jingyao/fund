import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { api } from "../../api/client";
import {
  Fund,
  FundDividend,
  FundNav,
  Holding,
  OpeningBalance,
  Transaction,
  TX_STATUS_LABELS,
} from "../../types";
import { Card, Badge } from "../../components/ui/Card";
import { Button } from "../../components/ui/Button";
import { Chart } from "../../components/Chart";
import { Dialog } from "../../components/ui/Dialog";
import { Input, Label } from "../../components/ui/Input";
import { FormEvent } from "react";
import { fmtMoney, fmtNav, fmtPercent, fmtShares, fmtSignedMoney, isNegative, isPositive } from "../../utils/format";

export default function FundDetailPage() {
  const { id } = useParams();
  const fundId = Number(id);
  const [fund, setFund] = useState<Fund | null>(null);
  const [holding, setHolding] = useState<Holding | null>(null);
  const [navs, setNavs] = useState<FundNav[]>([]);
  const [txs, setTxs] = useState<Transaction[]>([]);
  const [dividends, setDividends] = useState<FundDividend[]>([]);
  const [obOpen, setObOpen] = useState(false);
  const [navOpen, setNavOpen] = useState(false);
  const [error, setError] = useState("");

  const load = async () => {
    try {
      const [f, h, n, t, d] = await Promise.all([
        api.get<Fund>(`/api/funds/${fundId}`),
        api.get<Holding>(`/api/holdings/${fundId}`),
        api.get<FundNav[]>(`/api/funds/${fundId}/navs`),
        api.get<Transaction[]>(`/api/transactions?fund_id=${fundId}`),
        api.get<FundDividend[]>(`/api/funds/${fundId}/dividends`),
      ]);
      setFund(f);
      setHolding(h);
      setNavs(n);
      setTxs(t);
      setDividends(d);
    } catch (e) {
      setError((e as Error).message);
    }
  };

  useEffect(() => {
    load();
  }, [fundId]);

  const syncNav = async () => {
    await api.post(`/api/funds/${fundId}/navs/sync`);
    load();
  };

  if (error) return <div className="text-red-600">{error}</div>;
  if (!fund || !holding) return <div className="text-slate-500">加载中...</div>;

  const incomeCls = (v: string) =>
    isNegative(v) ? "text-loss" : isPositive(v) ? "text-profit" : "";

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-bold">
            {fund.user_alias || fund.fund_name}
            <span className="ml-2 text-sm font-normal text-slate-500">
              {fund.fund_code} · {fund.share_class} 类
            </span>
            {fund.special_rule && <Badge color="amber">特殊规则</Badge>}
            {holding.is_money_fund && <Badge color="blue">货币基金</Badge>}
          </h1>
          <div className="mt-1 text-sm text-slate-500">
            {fund.fund_company} · {fund.fund_manager} · {fund.fund_type} · 成立于 {fund.establish_date || "未知"}
          </div>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" onClick={() => setNavOpen(true)}>
            手动录入净值
          </Button>
          <Button variant="outline" onClick={syncNav}>
            同步净值
          </Button>
        </div>
      </div>

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-5">
        {[
          { label: "当前份额", value: fmtShares(holding.shares) },
          { label: "平均成本", value: fmtNav(holding.avg_cost) },
          { label: "最新净值", value: `${fmtNav(holding.latest_nav)} (${holding.latest_nav_date || "缺失"})` },
          { label: "当前市值", value: fmtMoney(holding.market_value) },
          {
            label: "累计收益",
            value: fmtSignedMoney(holding.total_income),
            cls: incomeCls(holding.total_income),
          },
        ].map((c) => (
          <Card key={c.label}>
            <div className="text-xs text-slate-500">{c.label}</div>
            <div className={`mt-1 text-lg font-semibold ${c.cls || ""}`}>{c.value}</div>
          </Card>
        ))}
      </div>
      {holding.is_money_fund && (
        <div className="text-sm text-slate-600 dark:text-slate-300">
          最新万份收益 {holding.latest_money_income || "—"} 元 · 七日年化 {holding.latest_seven_days || "—"}%（
          {holding.latest_nav_date || "无数据"}）· 货币基金收益按万份收益计算，净值恒为 1.0000
        </div>
      )}
      <div className="text-sm text-slate-600">
        持有收益 {fmtSignedMoney(holding.holding_income)} · 已实现收益 {fmtSignedMoney(holding.realized_income)} ·
        分红收益 {fmtSignedMoney(holding.dividend_income)} · 收益率 {fmtPercent(holding.holding_return_rate)}
      </div>

      <Card>
        <h3 className="mb-2 text-sm font-medium">
          {holding.is_money_fund ? "万份收益趋势" : "净值趋势"}
        </h3>
        <Chart
          option={{
            tooltip: { trigger: "axis" },
            xAxis: { type: "category", data: navs.map((n) => n.nav_date) },
            yAxis: { type: "value", scale: true },
            grid: { left: 60, right: 20, top: 20, bottom: 30 },
            series: [
              {
                type: "line",
                data: navs.map((n) =>
                  holding.is_money_fund ? Number(n.daily_growth) : Number(n.unit_nav)
                ),
                showSymbol: false,
                itemStyle: holding.is_money_fund ? { color: "#16a34a" } : undefined,
              },
            ],
          }}
        />
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <h3 className="mb-2 text-sm font-medium">买卖记录</h3>
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b text-left text-xs text-slate-500">
                <th className="py-1">T 日</th>
                <th>方向</th>
                <th className="text-right">金额/份额</th>
                <th className="text-right">净值</th>
                <th className="text-right">状态</th>
              </tr>
            </thead>
            <tbody>
              {txs.map((t) => (
                <tr key={t.id} className="border-b border-slate-100 dark:border-slate-800">
                  <td className="py-1.5">{t.trade_date}</td>
                  <td>{t.direction === "buy" ? "买入" : "卖出"}</td>
                  <td className="text-right">
                    {t.direction === "buy" ? fmtMoney(t.application_amount) : fmtShares(t.redemption_shares)}
                  </td>
                  <td className="text-right">{t.confirmed_nav ? fmtNav(t.confirmed_nav) : "缺失"}</td>
                  <td className="text-right">{TX_STATUS_LABELS[t.status]}</td>
                </tr>
              ))}
              {txs.length === 0 && (
                <tr>
                  <td colSpan={5} className="py-4 text-center text-slate-400">
                    暂无交易
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </Card>
        <Card>
          <h3 className="mb-2 text-sm font-medium">分红记录</h3>
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b text-left text-xs text-slate-500">
                <th className="py-1">权益登记日</th>
                <th>除息日</th>
                <th className="text-right">每份分红</th>
                <th>发放日</th>
              </tr>
            </thead>
            <tbody>
              {dividends.map((d) => (
                <tr key={d.id} className="border-b border-slate-100 dark:border-slate-800">
                  <td className="py-1.5">{d.record_date}</td>
                  <td>{d.ex_date}</td>
                  <td className="text-right">{fmtNav(d.dividend_per_share)}</td>
                  <td>{d.payment_date}</td>
                </tr>
              ))}
              {dividends.length === 0 && (
                <tr>
                  <td colSpan={4} className="py-4 text-center text-slate-400">
                    暂无分红记录（可在"同步"页面同步分红数据）
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </Card>
      </div>

      <Card>
        <div className="mb-2 flex items-center justify-between">
          <h3 className="text-sm font-medium">初始持仓</h3>
          <Button size="sm" variant="outline" onClick={() => setObOpen(true)}>
            录入初始持仓
          </Button>
        </div>
        <OpeningBalanceList fundId={fundId} onChanged={load} />
      </Card>
      <OpeningBalanceDialog fundId={fundId} open={obOpen} onClose={() => setObOpen(false)} onSaved={load} />
      <ManualNavDialog
        fundId={fundId}
        isMoneyFund={holding.is_money_fund}
        open={navOpen}
        onClose={() => setNavOpen(false)}
        onSaved={load}
      />
    </div>
  );
}

function ManualNavDialog({
  fundId,
  isMoneyFund,
  open,
  onClose,
  onSaved,
}: {
  fundId: number;
  isMoneyFund: boolean;
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [date, setDate] = useState("");
  const [nav, setNav] = useState("");
  const [income, setIncome] = useState("");
  const [sevenDays, setSevenDays] = useState("");
  const [error, setError] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      await api.post(`/api/funds/${fundId}/navs/manual`, {
        nav_date: date,
        unit_nav: isMoneyFund ? "" : nav,
        money_income: isMoneyFund ? income : "",
        seven_days: isMoneyFund ? sevenDays : "",
      });
      onSaved();
      onClose();
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <Dialog open={open} title="手动录入净值" onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div className="text-xs text-slate-500">
          用于净值缺失时人工补齐。录入后自动更新待净值交易。同一天重复录入会覆盖。
        </div>
        <div>
          <Label>净值日期</Label>
          <Input type="date" value={date} onChange={(e) => setDate(e.target.value)} required />
        </div>
        {isMoneyFund ? (
          <>
            <div>
              <Label>万份收益（元）</Label>
              <Input value={income} onChange={(e) => setIncome(e.target.value)} required placeholder="0.4309" />
            </div>
            <div>
              <Label>七日年化（%，可选）</Label>
              <Input value={sevenDays} onChange={(e) => setSevenDays(e.target.value)} placeholder="1.628" />
            </div>
          </>
        ) : (
          <div>
            <Label>单位净值</Label>
            <Input value={nav} onChange={(e) => setNav(e.target.value)} required placeholder="1.7331" />
          </div>
        )}
        {error && <div className="text-sm text-red-600">{error}</div>}
        <Button type="submit" className="w-full">
          保存
        </Button>
      </form>
    </Dialog>
  );
}

function OpeningBalanceList({ fundId, onChanged }: { fundId: number; onChanged: () => void }) {
  const [obs, setObs] = useState<OpeningBalance[]>([]);
  useEffect(() => {
    api.get<OpeningBalance[]>(`/api/opening-balances?fund_id=${fundId}`).then(setObs);
  }, [fundId, onChanged]);

  const del = async (id: number) => {
    if (!window.confirm("确认删除该初始持仓记录？")) return;
    await api.del(`/api/opening-balances/${id}`);
    onChanged();
  };

  if (obs.length === 0) return <div className="text-sm text-slate-400">未录入初始持仓</div>;
  return (
    <table className="w-full text-sm">
      <thead>
        <tr className="border-b text-left text-xs text-slate-500">
          <th className="py-1">基准日期</th>
          <th className="text-right">份额</th>
          <th className="text-right">成本</th>
          <th>准确性</th>
          <th className="text-right">操作</th>
        </tr>
      </thead>
      <tbody>
        {obs.map((o) => (
          <tr key={o.id} className="border-b border-slate-100 dark:border-slate-800">
            <td className="py-1.5">{o.snapshot_date}</td>
            <td className="text-right">{fmtShares(o.shares)}</td>
            <td className="text-right">{fmtMoney(o.cost_amount)}</td>
            <td>{o.data_accuracy === "estimated" ? "估算" : "实际"}</td>
            <td className="text-right">
              <Button variant="ghost" size="sm" onClick={() => del(o.id)}>
                删除
              </Button>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function OpeningBalanceDialog({
  fundId,
  open,
  onClose,
  onSaved,
}: {
  fundId: number;
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [date, setDate] = useState("");
  const [shares, setShares] = useState("");
  const [cost, setCost] = useState("");
  const [remark, setRemark] = useState("");
  const [error, setError] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      await api.post("/api/opening-balances", {
        fund_id: fundId,
        snapshot_date: date,
        shares: shares || "0",
        cost_amount: cost,
        remark,
      });
      onSaved();
      onClose();
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <Dialog open={open} title="录入初始持仓" onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div className="text-xs text-slate-500">
          初始持仓与正常买入交易分开保存。若只有投入金额没有份额，份额留空（填 0），系统按基准日净值估算并标记为估算数据。
        </div>
        <div>
          <Label>基准日期</Label>
          <Input type="date" value={date} onChange={(e) => setDate(e.target.value)} required />
        </div>
        <div>
          <Label>初始份额（无准确份额时留空）</Label>
          <Input value={shares} onChange={(e) => setShares(e.target.value)} />
        </div>
        <div>
          <Label>初始成本（元）</Label>
          <Input value={cost} onChange={(e) => setCost(e.target.value)} required />
        </div>
        <div>
          <Label>备注</Label>
          <Input value={remark} onChange={(e) => setRemark(e.target.value)} />
        </div>
        {error && <div className="text-sm text-red-600">{error}</div>}
        <Button type="submit" className="w-full">
          保存
        </Button>
      </form>
    </Dialog>
  );
}
