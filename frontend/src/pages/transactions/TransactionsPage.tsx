import { FormEvent, useEffect, useState } from "react";
import { api } from "../../api/client";
import {
  ACCURACY_LABELS,
  Fund,
  Transaction,
  TX_STATUS_LABELS,
} from "../../types";
import { Button } from "../../components/ui/Button";
import { Input, Label, Select } from "../../components/ui/Input";
import { Card, Badge } from "../../components/ui/Card";
import { Dialog } from "../../components/ui/Dialog";
import { fmtDateTime, fmtMoney, fmtNav, fmtShares, localInputToRFC3339, nowLocalInput } from "../../utils/format";

export default function TransactionsPage() {
  const [txs, setTxs] = useState<Transaction[]>([]);
  const [funds, setFunds] = useState<Fund[]>([]);
  const [filterFund, setFilterFund] = useState("");
  const [filterDirection, setFilterDirection] = useState("");
  const [filterStatus, setFilterStatus] = useState("");
  const [fromDate, setFromDate] = useState("");
  const [toDate, setToDate] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [editTx, setEditTx] = useState<Transaction | null>(null);
  const [confirmTx, setConfirmTx] = useState<Transaction | null>(null);
  const [error, setError] = useState("");

  const fundName = (id: number) => {
    const f = funds.find((x) => x.id === id);
    return f ? f.user_alias || f.fund_name : `#${id}`;
  };

  const load = () => {
    const params = new URLSearchParams();
    if (filterFund) params.set("fund_id", filterFund);
    if (filterDirection) params.set("direction", filterDirection);
    if (filterStatus) params.set("status", filterStatus);
    if (fromDate) params.set("from_date", fromDate);
    if (toDate) params.set("to_date", toDate);
    api
      .get<Transaction[]>(`/api/transactions?${params}`)
      .then(setTxs)
      .catch((e) => setError(e.message));
  };

  useEffect(() => {
    api.get<Fund[]>("/api/funds?include_archived=true").then(setFunds);
  }, []);

  useEffect(() => {
    load();
  }, [filterFund, filterDirection, filterStatus, fromDate, toDate]);

  const cancel = async (tx: Transaction) => {
    if (!window.confirm("确认撤销该交易？撤销后不再参与持仓计算。")) return;
    await api.post(`/api/transactions/${tx.id}/cancel`);
    load();
  };

  const del = async (tx: Transaction) => {
    if (!window.confirm("确认删除该交易？")) return;
    try {
      await api.del(`/api/transactions/${tx.id}`);
      load();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  // 一键确认：使用系统按 T 日净值自动计算的确认值
  const quickConfirm = async (tx: Transaction) => {
    try {
      await api.post(`/api/transactions/${tx.id}/confirm`, {
        actual_confirm_date: tx.expected_confirm_date,
        confirmed_shares: tx.direction === "buy" ? tx.confirmed_shares || tx.estimated_shares : undefined,
        confirmed_amount: tx.direction === "sell" ? tx.confirmed_amount : undefined,
      });
      load();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const hasAutoValue = (t: Transaction) =>
    t.direction === "buy" ? (t.confirmed_shares || t.estimated_shares) !== "" : t.confirmed_amount !== "";

  const statusColor = (s: string) =>
    s === "confirmed" ? "green" : s === "cancelled" ? "slate" : "amber";

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">交易管理</h1>
        <Button onClick={() => setCreateOpen(true)}>录入交易</Button>
      </div>
      {error && <div className="text-sm text-red-600">{error}</div>}
      <div className="flex flex-wrap items-center gap-2">
        <Select value={filterFund} onChange={(e) => setFilterFund(e.target.value)} className="max-w-44">
          <option value="">全部基金</option>
          {funds.map((f) => (
            <option key={f.id} value={f.id}>
              {f.user_alias || f.fund_name}
            </option>
          ))}
        </Select>
        <Select value={filterDirection} onChange={(e) => setFilterDirection(e.target.value)} className="max-w-28">
          <option value="">买/卖</option>
          <option value="buy">买入</option>
          <option value="sell">卖出</option>
        </Select>
        <Select value={filterStatus} onChange={(e) => setFilterStatus(e.target.value)} className="max-w-28">
          <option value="">全部状态</option>
          {Object.entries(TX_STATUS_LABELS).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
        <Input type="date" value={fromDate} onChange={(e) => setFromDate(e.target.value)} className="max-w-36" />
        <span className="text-slate-400">至</span>
        <Input type="date" value={toDate} onChange={(e) => setToDate(e.target.value)} className="max-w-36" />
      </div>
      <Card className="overflow-x-auto">
        <table className="w-full min-w-[1100px] text-sm">
          <thead>
            <tr className="border-b text-left text-xs text-slate-500">
              <th className="py-2 pr-3">申请时间</th>
              <th className="pr-3">基金</th>
              <th className="pr-3">方向</th>
              <th className="pr-3 text-right">金额(元)</th>
              <th className="pr-3 text-right">份额</th>
              <th className="pr-3">T 日</th>
              <th className="pr-3 text-right">T 日净值</th>
              <th className="pr-3">预计确认日</th>
              <th className="pr-3">状态</th>
              <th className="pr-3">准确性</th>
              <th className="text-right">操作</th>
            </tr>
          </thead>
          <tbody>
            {txs.map((t) => (
              <tr key={t.id} className="border-b border-slate-100 dark:border-slate-800">
                <td className="whitespace-nowrap py-2 pr-3 text-xs">{fmtDateTime(t.application_time)}</td>
                <td className="max-w-32 truncate pr-3">{fundName(t.fund_id)}</td>
                <td>
                  <Badge color={t.direction === "buy" ? "green" : "red"}>
                    {t.direction === "buy" ? "买入" : "卖出"}
                  </Badge>
                </td>
                <td className="whitespace-nowrap pr-3 text-right">
                  {/* 金额：买入=申购金额；卖出=赎回金额（待净值时显示缺失） */}
                  {t.direction === "buy"
                    ? fmtMoney(t.application_amount)
                    : t.confirmed_amount
                      ? fmtMoney(t.confirmed_amount)
                      : "待净值"}
                  {Number(t.fee_amount) > 0 && (
                    <div className="text-xs text-slate-400">费 {fmtMoney(t.fee_amount)}</div>
                  )}
                </td>
                <td className="whitespace-nowrap pr-3 text-right">
                  {/* 份额：买入=确认份额（待净值时显示缺失）；卖出=卖出份额 */}
                  {t.direction === "buy"
                    ? t.confirmed_shares
                      ? fmtShares(t.confirmed_shares)
                      : "待净值"
                    : fmtShares(t.redemption_shares)}
                </td>
                <td className="whitespace-nowrap pr-3">{t.trade_date}</td>
                <td className="whitespace-nowrap pr-3 text-right">{t.confirmed_nav ? fmtNav(t.confirmed_nav) : "缺失"}</td>
                <td className="whitespace-nowrap pr-3">{t.expected_confirm_date}</td>
                <td>
                  <Badge color={statusColor(t.status)}>{TX_STATUS_LABELS[t.status]}</Badge>
                </td>
                <td className="pr-3 text-xs text-slate-500">{ACCURACY_LABELS[t.data_accuracy]}</td>
                <td className="whitespace-nowrap text-right">
                  {t.status !== "confirmed" && t.status !== "cancelled" && (
                    <>
                      {hasAutoValue(t) && (
                        <Button variant="ghost" size="sm" onClick={() => quickConfirm(t)}>
                          一键确认
                        </Button>
                      )}
                      <Button variant="ghost" size="sm" onClick={() => setConfirmTx(t)}>
                        确认
                      </Button>
                      <Button variant="ghost" size="sm" onClick={() => setEditTx(t)}>
                        编辑
                      </Button>
                    </>
                  )}
                  {t.status !== "cancelled" && (
                    <Button variant="ghost" size="sm" onClick={() => cancel(t)}>
                      撤销
                    </Button>
                  )}
                  {t.status !== "confirmed" && (
                    <Button variant="ghost" size="sm" onClick={() => del(t)}>
                      删除
                    </Button>
                  )}
                </td>
              </tr>
            ))}
            {txs.length === 0 && (
              <tr>
                <td colSpan={11} className="py-8 text-center text-slate-400">
                  暂无交易记录
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </Card>
      <CreateTxDialog
        open={createOpen}
        funds={funds.filter((f) => f.status === "active")}
        onClose={() => setCreateOpen(false)}
        onSaved={load}
      />
      {editTx && (
        <EditTxDialog tx={editTx} onClose={() => setEditTx(null)} onSaved={load} />
      )}
      {confirmTx && (
        <ConfirmTxDialog tx={confirmTx} onClose={() => setConfirmTx(null)} onSaved={load} />
      )}
    </div>
  );
}

function CreateTxDialog({
  open,
  funds,
  onClose,
  onSaved,
}: {
  open: boolean;
  funds: Fund[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const [fundId, setFundId] = useState("");
  const [direction, setDirection] = useState("buy");
  const [amount, setAmount] = useState("");
  const [shares, setShares] = useState("");
  const [fee, setFee] = useState("");
  const [appTime, setAppTime] = useState(nowLocalInput());
  const [remark, setRemark] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api.post("/api/transactions", {
        fund_id: Number(fundId),
        direction,
        amount,
        shares,
        fee_amount: fee || "",
        application_time: localInputToRFC3339(appTime),
        remark,
      });
      onSaved();
      onClose();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} title="录入交易" onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div>
          <Label>基金</Label>
          <Select value={fundId} onChange={(e) => setFundId(e.target.value)} required>
            <option value="">请选择</option>
            {funds.map((f) => (
              <option key={f.id} value={f.id}>
                {f.user_alias || f.fund_name} ({f.fund_code})
              </option>
            ))}
          </Select>
        </div>
        <div>
          <Label>方向</Label>
          <Select value={direction} onChange={(e) => setDirection(e.target.value)}>
            <option value="buy">买入（按金额）</option>
            <option value="sell">卖出（按份额）</option>
          </Select>
        </div>
        {direction === "buy" ? (
          <div>
            <Label>申购金额（元，含申购费的总投入）</Label>
            <Input value={amount} onChange={(e) => setAmount(e.target.value)} required placeholder="1000" />
          </div>
        ) : (
          <div>
            <Label>卖出份额</Label>
            <Input value={shares} onChange={(e) => setShares(e.target.value)} required placeholder="100" />
          </div>
        )}
        <div>
          <Label>{direction === "buy" ? "申购费（元，可选）" : "赎回费（元，可选）"}</Label>
          <Input value={fee} onChange={(e) => setFee(e.target.value)} placeholder="0.00" />
        </div>
        <div>
          <Label>申请时间（15:00 前归当日 T 日，之后归下一交易日）</Label>
          <Input type="datetime-local" value={appTime} onChange={(e) => setAppTime(e.target.value)} required />
        </div>
        <div>
          <Label>备注</Label>
          <Input value={remark} onChange={(e) => setRemark(e.target.value)} />
        </div>
        {error && <div className="text-sm text-red-600">{error}</div>}
        <Button type="submit" className="w-full" disabled={loading}>
          {loading ? "提交中..." : "提交"}
        </Button>
      </form>
    </Dialog>
  );
}

function EditTxDialog({ tx, onClose, onSaved }: { tx: Transaction; onClose: () => void; onSaved: () => void }) {
  const [amount, setAmount] = useState(tx.application_amount);
  const [shares, setShares] = useState(tx.redemption_shares);
  const [fee, setFee] = useState(tx.fee_amount || "");
  const [remark, setRemark] = useState(tx.remark);
  const [error, setError] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      await api.put(`/api/transactions/${tx.id}`, {
        amount: tx.direction === "buy" ? amount : undefined,
        shares: tx.direction === "sell" ? shares : undefined,
        fee_amount: fee || "0",
        remark,
      });
      onSaved();
      onClose();
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <Dialog open title={`编辑交易 #${tx.id}`} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        {tx.direction === "buy" ? (
          <div>
            <Label>申购金额（含申购费）</Label>
            <Input value={amount} onChange={(e) => setAmount(e.target.value)} required />
          </div>
        ) : (
          <div>
            <Label>卖出份额</Label>
            <Input value={shares} onChange={(e) => setShares(e.target.value)} required />
          </div>
        )}
        <div>
          <Label>{tx.direction === "buy" ? "申购费" : "赎回费"}</Label>
          <Input value={fee} onChange={(e) => setFee(e.target.value)} placeholder="0.00" />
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

function ConfirmTxDialog({ tx, onClose, onSaved }: { tx: Transaction; onClose: () => void; onSaved: () => void }) {
  // 系统按 T 日净值自动计算的确认值（可手动修改）
  const autoShares = tx.confirmed_shares || tx.estimated_shares;
  const [confirmDate, setConfirmDate] = useState(tx.expected_confirm_date);
  const [shares, setShares] = useState(autoShares);
  const [amount, setAmount] = useState(tx.confirmed_amount);
  const [error, setError] = useState("");

  const hasAutoValue = tx.direction === "buy" ? autoShares !== "" : tx.confirmed_amount !== "";

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      await api.post(`/api/transactions/${tx.id}/confirm`, {
        actual_confirm_date: confirmDate,
        confirmed_shares: tx.direction === "buy" ? shares : undefined,
        confirmed_amount: tx.direction === "sell" ? amount : undefined,
      });
      onSaved();
      onClose();
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <Dialog open title={`确认交易 #${tx.id}`} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        {hasAutoValue ? (
          <div className="rounded-md bg-slate-50 p-3 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
            已按 T 日（{tx.trade_date}）净值自动计算确认值，如无差异可直接确认；与基金公司确认结果不一致时可手动修改。
          </div>
        ) : (
          <div className="rounded-md bg-amber-50 p-3 text-xs text-amber-700 dark:bg-amber-900/40 dark:text-amber-300">
            T 日净值缺失，暂无法自动计算。请先在"同步"页面同步该基金净值，或手动输入确认值。
          </div>
        )}
        <div>
          <Label>实际确认日期</Label>
          <Input type="date" value={confirmDate} onChange={(e) => setConfirmDate(e.target.value)} required />
        </div>
        {tx.direction === "buy" ? (
          <div>
            <Label>确认份额</Label>
            <Input value={shares} onChange={(e) => setShares(e.target.value)} required />
          </div>
        ) : (
          <div>
            <Label>赎回金额</Label>
            <Input value={amount} onChange={(e) => setAmount(e.target.value)} />
          </div>
        )}
        {error && <div className="text-sm text-red-600">{error}</div>}
        <Button type="submit" className="w-full">
          确认
        </Button>
      </form>
    </Dialog>
  );
}
