import { FormEvent, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api/client";
import { CATEGORY_LABELS, Fund } from "../../types";
import { Button } from "../../components/ui/Button";
import { Input, Label, Select } from "../../components/ui/Input";
import { Card, Badge } from "../../components/ui/Card";
import { Dialog } from "../../components/ui/Dialog";

export default function FundsPage() {
  const [funds, setFunds] = useState<Fund[]>([]);
  const [search, setSearch] = useState("");
  const [showArchived, setShowArchived] = useState(false);
  const [addOpen, setAddOpen] = useState(false);
  const [editFund, setEditFund] = useState<Fund | null>(null);
  const [error, setError] = useState("");

  const load = () =>
    api
      .get<Fund[]>(`/api/funds?include_archived=${showArchived}`)
      .then(setFunds)
      .catch((e) => setError(e.message));

  useEffect(() => {
    load();
  }, [showArchived]);

  const filtered = funds.filter(
    (f) =>
      !search ||
      f.fund_code.includes(search) ||
      f.fund_name.includes(search) ||
      (f.user_alias || "").includes(search)
  );

  const archive = async (f: Fund) => {
    await api.post(`/api/funds/${f.id}/${f.status === "active" ? "archive" : "restore"}`);
    load();
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">基金管理</h1>
        <Button onClick={() => setAddOpen(true)}>添加基金</Button>
      </div>
      {error && <div className="text-sm text-red-600">{error}</div>}
      <div className="flex items-center gap-3">
        <Input
          placeholder="搜索代码 / 名称 / 别名"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          className="max-w-xs"
        />
        <label className="flex items-center gap-1 text-sm text-slate-600">
          <input type="checkbox" checked={showArchived} onChange={(e) => setShowArchived(e.target.checked)} />
          显示已归档
        </label>
      </div>
      <Card>
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b text-left text-xs text-slate-500">
              <th className="py-2">代码</th>
              <th>名称</th>
              <th>类别</th>
              <th>官方类型</th>
              <th>统计分类</th>
              <th>公司</th>
              <th>状态</th>
              <th className="text-right">操作</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((f) => (
              <tr key={f.id} className="border-b border-slate-100 dark:border-slate-800">
                <td className="py-2 font-mono">{f.fund_code}</td>
                <td>
                  <Link to={`/funds/${f.id}`} className="hover:underline">
                    {f.user_alias || f.fund_name}
                  </Link>
                  {f.special_rule && <Badge color="amber">特殊规则</Badge>}
                </td>
                <td>{f.share_class}</td>
                <td>{f.fund_type}</td>
                <td>{CATEGORY_LABELS[f.user_category]}</td>
                <td>{f.fund_company}</td>
                <td>
                  <Badge color={f.status === "active" ? "green" : "slate"}>
                    {f.status === "active" ? "正常" : "已归档"}
                  </Badge>
                </td>
                <td className="text-right">
                  <Button variant="ghost" size="sm" onClick={() => setEditFund(f)}>
                    编辑
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => archive(f)}>
                    {f.status === "active" ? "归档" : "恢复"}
                  </Button>
                </td>
              </tr>
            ))}
            {filtered.length === 0 && (
              <tr>
                <td colSpan={8} className="py-8 text-center text-slate-400">
                  暂无基金，点击右上角"添加基金"开始
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </Card>
      <AddFundDialog open={addOpen} onClose={() => setAddOpen(false)} onSaved={load} />
      {editFund && (
        <EditFundDialog fund={editFund} onClose={() => setEditFund(null)} onSaved={load} />
      )}
    </div>
  );
}

function AddFundDialog({ open, onClose, onSaved }: { open: boolean; onClose: () => void; onSaved: () => void }) {
  const [code, setCode] = useState("");
  const [preview, setPreview] = useState<{ Name: string; FundType: string } | null>(null);
  const [alias, setAlias] = useState("");
  const [category, setCategory] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  const searchCode = async () => {
    setError("");
    setPreview(null);
    try {
      const basic = await api.get<{ Name: string; FundType: string }>(`/api/funds/search?code=${code}`);
      setPreview(basic);
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api.post("/api/funds", { code, user_alias: alias, user_category: category });
      onSaved();
      onClose();
      setCode("");
      setPreview(null);
      setAlias("");
      setCategory("");
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Dialog open={open} title="添加基金" onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div>
          <Label>基金代码</Label>
          <div className="flex gap-2">
            <Input value={code} onChange={(e) => setCode(e.target.value)} placeholder="如 003096" required />
            <Button type="button" variant="outline" onClick={searchCode}>
              识别
            </Button>
          </div>
        </div>
        {preview && (
          <div className="rounded-md bg-slate-50 p-3 text-sm">
            <div>名称：{preview.Name}</div>
            <div>官方类型：{preview.FundType}</div>
          </div>
        )}
        <div>
          <Label>自定义别名（可选）</Label>
          <Input value={alias} onChange={(e) => setAlias(e.target.value)} />
        </div>
        <div>
          <Label>统计分类（可选，默认按官方类型推断）</Label>
          <Select value={category} onChange={(e) => setCategory(e.target.value)}>
            <option value="">自动</option>
            {Object.entries(CATEGORY_LABELS).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        </div>
        {error && <div className="text-sm text-red-600">{error}</div>}
        <Button type="submit" className="w-full" disabled={loading}>
          {loading ? "添加中..." : "确认添加"}
        </Button>
      </form>
    </Dialog>
  );
}

function EditFundDialog({ fund, onClose, onSaved }: { fund: Fund; onClose: () => void; onSaved: () => void }) {
  const [alias, setAlias] = useState(fund.user_alias);
  const [category, setCategory] = useState(fund.user_category);
  const [remark, setRemark] = useState(fund.remark);
  const [dividendMethod, setDividendMethod] = useState(fund.dividend_method || "cash");
  const [error, setError] = useState("");

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      await api.put(`/api/funds/${fund.id}`, {
        user_alias: alias,
        user_category: category,
        remark,
        dividend_method: dividendMethod,
      });
      onSaved();
      onClose();
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <Dialog open title={`编辑 ${fund.fund_name}`} onClose={onClose}>
      <form onSubmit={submit} className="space-y-4">
        <div className="text-xs text-slate-500">
          官方资料（名称/类型/公司）由数据源维护，不可手动修改。
        </div>
        <div>
          <Label>自定义别名</Label>
          <Input value={alias} onChange={(e) => setAlias(e.target.value)} />
        </div>
        <div>
          <Label>统计分类</Label>
          <Select value={category} onChange={(e) => setCategory(e.target.value)}>
            {Object.entries(CATEGORY_LABELS).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </Select>
        </div>
        <div>
          <Label>分红方式（影响分红收益计算）</Label>
          <Select value={dividendMethod} onChange={(e) => setDividendMethod(e.target.value)}>
            <option value="cash">现金分红</option>
            <option value="reinvest">红利再投资</option>
          </Select>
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
