import { useEffect, useState } from "react";
import { api } from "../../api/client";
import { CronTask, Fund, SyncStatus } from "../../types";
import { Button } from "../../components/ui/Button";
import { Card, Badge } from "../../components/ui/Card";
import { fmtDateTime } from "../../utils/format";

const taskLabels: Record<string, string> = {
  nav: "正式净值同步",
  dividend: "分红数据同步",
  profile: "基金资料更新",
  calendar: "交易日历同步",
  missing: "净值缺失检查",
  backup: "数据库备份",
  all: "全部同步",
};

// 同步状态 key 的中文名
function statusLabel(key: string, funds: Fund[]): string {
  if (key.startsWith("sync:nav:")) {
    const id = Number(key.replace("sync:nav:", ""));
    const f = funds.find((x) => x.id === id);
    return `${f ? f.user_alias || f.fund_name : `#${id}`} · 净值同步`;
  }
  const labels: Record<string, string> = {
    "sync:calendar:last": "交易日历同步",
    "sync:global:last": "全部净值同步",
    "sync:global:error": "全局同步错误",
    "sync:dividend:last": "分红同步",
    "sync:missing:last": "净值缺失检查",
    "sync:profile:last": "基金资料更新",
  };
  return labels[key] || key;
}

export default function SyncPage() {
  const [status, setStatus] = useState<SyncStatus[]>([]);
  const [funds, setFunds] = useState<Fund[]>([]);
  const [cronTasks, setCronTasks] = useState<CronTask[]>([]);
  const [running, setRunning] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const load = () => {
    api.get<SyncStatus[]>("/api/sync/status").then(setStatus).catch((e) => setError(e.message));
    api.get<Fund[]>("/api/funds?include_archived=true").then(setFunds);
    api.get<CronTask[]>("/api/settings/cron").then(setCronTasks).catch(() => {});
  };

  useEffect(() => {
    load();
  }, []);

  const run = async (task: string) => {
    setRunning(task);
    setError("");
    setMessage("");
    try {
      await api.post("/api/sync/run", { task });
      setMessage(`${taskLabels[task]}完成`);
      load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setRunning("");
    }
  };

  const syncFund = async (id: number) => {
    setRunning(`fund-${id}`);
    setError("");
    try {
      await api.post(`/api/funds/${id}/navs/sync`);
      setMessage("基金净值同步完成");
      load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setRunning("");
    }
  };

  const statusOf = (key: string) => status.find((s) => s.key === key);
  const isFailed = (v: string) => v.startsWith("失败");

  // 日志按时间排列（最新在前）；单只基金的净值同步记录在下方表格展示，此处只列全局任务日志
  const sorted = [...status]
    .filter((s) => !s.key.startsWith("sync:nav:"))
    .sort((a, b) => new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime());

  // 日志时间简写：MM-DD HH:mm
  const fmtShort = (v: string) => {
    const d = new Date(v);
    if (Number.isNaN(d.getTime())) return v;
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  };

  return (
    <div className="space-y-4">
      <h1 className="text-xl font-bold">数据同步</h1>
      {error && <div className="rounded-md bg-red-50 p-3 text-sm text-red-600 dark:bg-red-900/30 dark:text-red-400">{error}</div>}
      {message && <div className="rounded-md bg-green-50 p-3 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-400">{message}</div>}

      <Card>
        <h3 className="mb-3 text-sm font-medium">手动同步</h3>
        <div className="flex flex-wrap gap-2">
          {Object.entries(taskLabels).map(([task, label]) => (
            <Button key={task} variant="outline" disabled={running !== ""} onClick={() => run(task)}>
              {running === task ? "执行中..." : label}
            </Button>
          ))}
        </div>
        <div className="mt-2 text-xs text-slate-500">
          定时任务（北京时间）：
          {cronTasks.length > 0
            ? cronTasks.map((t) => `${t.label} ${t.time}`).join("；")
            : "加载中…"}
          。可在"设置"页修改。
        </div>
      </Card>

      <Card>
        <div className="mb-3 flex items-center justify-between">
          <h3 className="text-sm font-medium">同步日志</h3>
          <span className="text-xs text-slate-400">按时间倒序 · 单只基金净值同步结果见下方表格</span>
        </div>
        {/* 固定区域，超出滚动，避免页面被日志撑长 */}
        <div className="max-h-80 space-y-1 overflow-y-auto">
          {sorted.map((s) => (
            <div key={s.key} className="border-b border-slate-100 py-2 last:border-0 dark:border-slate-800">
              <div className="flex items-center gap-3">
                <span className="w-20 shrink-0 font-mono text-xs text-slate-400">
                  {fmtShort(s.updated_at)}
                </span>
                <span className="text-sm font-medium">{statusLabel(s.key, funds)}</span>
                <Badge color={isFailed(s.value) ? "red" : "green"}>
                  {isFailed(s.value) ? "失败" : "正常"}
                </Badge>
              </div>
              <div
                className={`mt-0.5 break-all pl-[5.75rem] text-xs ${
                  isFailed(s.value) ? "text-red-600 dark:text-red-400" : "text-slate-500"
                }`}
              >
                {s.value}
              </div>
            </div>
          ))}
          {sorted.length === 0 && <div className="text-slate-400">暂无同步记录</div>}
        </div>
      </Card>

      <Card>
        <h3 className="mb-3 text-sm font-medium">单只基金净值同步</h3>
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b text-left text-xs text-slate-500">
                <th className="py-1 pr-4">基金</th>
                <th className="pr-4">代码</th>
                <th className="pr-4">最近净值同步结果</th>
                <th className="text-right">操作</th>
              </tr>
            </thead>
            <tbody>
              {funds.map((f) => {
                const st = statusOf(`sync:nav:${f.id}`);
                return (
                  <tr key={f.id} className="border-b border-slate-100 dark:border-slate-800">
                    <td className="py-1.5 pr-4">{f.user_alias || f.fund_name}</td>
                    <td className="pr-4 font-mono">{f.fund_code}</td>
                    <td className="pr-4 text-xs">
                      {st ? (
                        <>
                          <span className={isFailed(st.value) ? "text-red-600 dark:text-red-400" : "text-slate-600 dark:text-slate-300"}>
                            {st.value}
                          </span>
                          <span className="ml-2 text-slate-400">{fmtDateTime(st.updated_at)}</span>
                        </>
                      ) : (
                        <span className="text-slate-400">未同步</span>
                      )}
                    </td>
                    <td className="text-right">
                      <Button variant="ghost" size="sm" disabled={running !== ""} onClick={() => syncFund(f.id)}>
                        同步净值
                      </Button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
