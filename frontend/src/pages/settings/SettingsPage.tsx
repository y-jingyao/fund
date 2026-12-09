import { FormEvent, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api } from "../../api/client";
import { DASH_CHART_KEYS, DashboardSettings } from "../../types";
import { Button } from "../../components/ui/Button";
import { Input, Label } from "../../components/ui/Input";
import { Card } from "../../components/ui/Card";

const CHART_OPTIONS: { key: string; label: string }[] = [
  { key: DASH_CHART_KEYS.value, label: "投资总额趋势" },
  { key: DASH_CHART_KEYS.cumIncome, label: "收益趋势（累计）" },
  { key: DASH_CHART_KEYS.dailyIncome, label: "每日收益" },
  { key: DASH_CHART_KEYS.group, label: "分组图表（四类分组）" },
  { key: DASH_CHART_KEYS.allocation, label: "四类基金分布" },
  { key: DASH_CHART_KEYS.fundBar, label: "基金配置比例" },
];

export default function SettingsPage() {
  const [username, setUsername] = useState("");
  const [newUsername, setNewUsername] = useState("");
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [charts, setCharts] = useState<DashboardSettings>({});
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const navigate = useNavigate();

  useEffect(() => {
    api.get<{ username: string }>("/api/auth/me").then((u) => {
      setUsername(u.username);
      setNewUsername(u.username);
    });
    api.get<DashboardSettings>("/api/settings/dashboard").then(setCharts);
  }, []);

  const submitUsername = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setMessage("");
    const name = newUsername.trim();
    if (name === username) {
      setError("账号名未变化");
      return;
    }
    try {
      await api.put("/api/auth/username", { username: name });
      setUsername(name);
      setMessage("账号名已修改");
    } catch (err) {
      setError((err as Error).message);
    }
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setMessage("");
    if (newPassword !== confirmPassword) {
      setError("两次输入的新密码不一致");
      return;
    }
    if (newPassword.length < 8) {
      setError("新密码至少 8 位");
      return;
    }
    try {
      await api.put("/api/auth/password", { old_password: oldPassword, new_password: newPassword });
      setMessage("密码已修改，请重新登录");
      setTimeout(() => navigate("/login"), 1500);
    } catch (err) {
      setError((err as Error).message);
    }
  };

  const toggleChart = async (key: string) => {
    const next = { ...charts, [key]: charts[key] === "0" ? "1" : "0" };
    setCharts(next);
    try {
      await api.put("/api/settings/dashboard", { [key]: next[key] });
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <div className="space-y-4">
      <h1 className="text-xl font-bold">设置</h1>
      {error && <div className="rounded-md bg-red-50 p-3 text-sm text-red-600 dark:bg-red-900/30 dark:text-red-400">{error}</div>}
      {message && <div className="rounded-md bg-green-50 p-3 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-400">{message}</div>}

      <Card className="max-w-md">
        <h3 className="mb-4 text-sm font-medium">修改账号名（当前：{username}）</h3>
        <form onSubmit={submitUsername} className="space-y-4">
          <div>
            <Label>新账号名（2-32 个字符）</Label>
            <Input value={newUsername} onChange={(e) => setNewUsername(e.target.value)} required />
          </div>
          <Button type="submit" className="w-full">
            修改账号名
          </Button>
        </form>
      </Card>

      <Card className="max-w-md">
        <h3 className="mb-4 text-sm font-medium">修改密码</h3>
        <form onSubmit={submit} className="space-y-4">
          <div>
            <Label>原密码</Label>
            <Input type="password" value={oldPassword} onChange={(e) => setOldPassword(e.target.value)} required />
          </div>
          <div>
            <Label>新密码（至少 8 位）</Label>
            <Input type="password" value={newPassword} onChange={(e) => setNewPassword(e.target.value)} required />
          </div>
          <div>
            <Label>确认新密码</Label>
            <Input
              type="password"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              required
            />
          </div>
          <Button type="submit" className="w-full">
            修改密码
          </Button>
        </form>
      </Card>

      <Card className="max-w-md">
        <h3 className="mb-1 text-sm font-medium">总览图表显示</h3>
        <p className="mb-3 text-xs text-slate-500">勾选后总览页显示对应图表，即时生效。</p>
        <div className="space-y-2">
          {CHART_OPTIONS.map((o) => (
            <label key={o.key} className="flex cursor-pointer items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={charts[o.key] !== "0"}
                onChange={() => toggleChart(o.key)}
                className="h-4 w-4"
              />
              {o.label}
            </label>
          ))}
          <label className="flex cursor-pointer items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={charts[DASH_CHART_KEYS.mergeValueGroup] === "1"}
              onChange={() => toggleChart(DASH_CHART_KEYS.mergeValueGroup)}
              className="h-4 w-4"
            />
            投资总额并入分组金额图（隐藏独立的投资总额趋势图）
          </label>
        </div>
      </Card>
    </div>
  );
}
