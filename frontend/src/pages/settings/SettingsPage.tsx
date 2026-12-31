import { FormEvent, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api } from "../../api/client";
import { CronTask, VersionInfo } from "../../types";
import { Button } from "../../components/ui/Button";
import { Input, Label } from "../../components/ui/Input";
import { Card } from "../../components/ui/Card";

export default function SettingsPage() {
  const [username, setUsername] = useState("");
  const [newUsername, setNewUsername] = useState("");
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [cronTasks, setCronTasks] = useState<CronTask[]>([]);
  const [cronTimes, setCronTimes] = useState<Record<string, string>>({});
  const [versionInfo, setVersionInfo] = useState<VersionInfo | null>(null);
  const [checking, setChecking] = useState(false);
  const [updating, setUpdating] = useState(false);
  const [updateNote, setUpdateNote] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const navigate = useNavigate();

  useEffect(() => {
    api.get<{ username: string }>("/api/auth/me").then((u) => {
      setUsername(u.username);
      setNewUsername(u.username);
    });
    api.get<CronTask[]>("/api/settings/cron").then((list) => {
      setCronTasks(list);
      const times: Record<string, string> = {};
      for (const t of list) {
        // 仅每日型任务可显示为时间输入；其他显示原始 cron
        times[t.name] = /^\d{2}:\d{2}$/.test(t.time) ? t.time : "";
      }
      setCronTimes(times);
    });
    api
      .get<VersionInfo>("/api/system/version")
      .then(setVersionInfo)
      .catch(() => {});
  }, []);

  const checkVersion = async () => {
    setChecking(true);
    setError("");
    setUpdateNote("");
    try {
      setVersionInfo(await api.get<VersionInfo>("/api/system/version"));
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setChecking(false);
    }
  };

  const doUpdate = async () => {
    setUpdating(true);
    setError("");
    setUpdateNote("正在下载更新包并替换文件…");
    try {
      await api.post("/api/system/update");
    } catch (err) {
      setUpdating(false);
      setUpdateNote("");
      setError((err as Error).message);
      return;
    }
    // 等待服务重启后自动刷新页面
    setUpdateNote("更新成功，服务正在重启…");
    for (let i = 0; i < 60; i++) {
      await new Promise((r) => setTimeout(r, 1000));
      try {
        const v = await api.get<VersionInfo>("/api/system/version");
        if (v.current && v.current !== versionInfo?.current) {
          setUpdateNote(`已更新到 ${v.current}，正在刷新页面…`);
          setTimeout(() => window.location.reload(), 800);
          return;
        }
      } catch {
        // 服务重启中，继续等待
      }
    }
    setUpdating(false);
    setUpdateNote("服务恢复超时，请手动刷新页面检查版本");
  };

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

  const submitCron = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    setMessage("");
    // 只提交已填写时间的任务
    const body: Record<string, string> = {};
    for (const [k, v] of Object.entries(cronTimes)) {
      if (v) body[k] = v;
    }
    try {
      await api.put("/api/settings/cron", body);
      setMessage("定时任务时间已保存并立即生效");
    } catch (err) {
      setError((err as Error).message);
    }
  };

  return (
    <div className="space-y-4">
      <h1 className="text-center text-xl font-bold">设置</h1>
      <div className="mx-auto max-w-md space-y-4">
        {error && <div className="rounded-md bg-red-50 p-3 text-sm text-red-600 dark:bg-red-900/30 dark:text-red-400">{error}</div>}
        {message && <div className="rounded-md bg-green-50 p-3 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-400">{message}</div>}

        <Card>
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

        <Card>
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

        <Card>
          <h3 className="mb-1 text-sm font-medium">定时任务（每日，北京时间）</h3>
          <p className="mb-3 text-xs text-slate-500">保存后立即生效，无需重启服务。</p>
          <form onSubmit={submitCron} className="space-y-3">
            {cronTasks.map((t) => (
              <div key={t.name} className="flex items-center justify-between gap-4">
                <Label className="mb-0">{t.label}</Label>
                {/^\d{2}:\d{2}$/.test(t.time) || cronTimes[t.name] !== "" ? (
                  <Input
                    type="time"
                    className="w-32"
                    value={cronTimes[t.name] ?? ""}
                    onChange={(e) => setCronTimes({ ...cronTimes, [t.name]: e.target.value })}
                    required
                  />
                ) : (
                  <span className="font-mono text-xs text-slate-500" title="非每日型任务，需在配置文件中修改">
                    {t.spec}
                  </span>
                )}
              </div>
            ))}
            <Button type="submit" className="w-full">
              保存定时任务时间
            </Button>
          </form>
        </Card>

        <Card>
          <h3 className="mb-3 text-sm font-medium">版本与更新</h3>
          <div className="space-y-2 text-sm">
            <div className="flex items-center justify-between">
              <span className="text-slate-500">当前版本</span>
              <span className="font-mono">{versionInfo?.current || "—"}</span>
            </div>
            {versionInfo && !versionInfo.configured && (
              <div className="rounded-md bg-slate-50 p-2 text-xs text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                未配置更新仓库。请在服务器 config.json 中设置{" "}
                <code className="rounded bg-slate-200 px-1 dark:bg-slate-700">"update_repo": "GitHub用户名/仓库名"</code>
                （或环境变量 FUN_UPDATE_REPO），重启后即可在线检查与更新。
              </div>
            )}
            {versionInfo?.configured && (
              <>
                <div className="flex items-center justify-between">
                  <span className="text-slate-500">仓库</span>
                  <span className="font-mono text-xs">{versionInfo.repo}</span>
                </div>
                {versionInfo.latest && (
                  <div className="flex items-center justify-between">
                    <span className="text-slate-500">最新版本</span>
                    <span className="font-mono">{versionInfo.latest}</span>
                  </div>
                )}
                {versionInfo.check_error && (
                  <div className="rounded-md bg-amber-50 p-2 text-xs text-amber-700 dark:bg-amber-900/40 dark:text-amber-300">
                    {versionInfo.check_error}
                  </div>
                )}
                {versionInfo.latest && !versionInfo.check_error && (
                  <div className="text-xs text-slate-500">
                    {versionInfo.has_update ? "发现新版本" : "已是最新版本"}
                    {versionInfo.published_at && ` · 发布于 ${versionInfo.published_at.slice(0, 10)}`}
                  </div>
                )}
                {versionInfo.has_update && versionInfo.release_notes && (
                  <pre className="max-h-40 overflow-y-auto whitespace-pre-wrap rounded-md bg-slate-50 p-2 text-xs text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                    {versionInfo.release_notes}
                  </pre>
                )}
                {updateNote && <div className="text-xs text-blue-600 dark:text-blue-400">{updateNote}</div>}
                <div className="flex gap-2 pt-1">
                  <Button variant="outline" onClick={checkVersion} disabled={checking || updating} className="flex-1">
                    {checking ? "检查中..." : "检查更新"}
                  </Button>
                  {versionInfo.has_update && (
                    <Button onClick={doUpdate} disabled={updating} className="flex-1">
                      {updating ? "更新中..." : "立即更新"}
                    </Button>
                  )}
                </div>
              </>
            )}
          </div>
        </Card>
      </div>
    </div>
  );
}
