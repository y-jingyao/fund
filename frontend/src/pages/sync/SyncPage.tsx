import { useEffect, useState } from "react";
import { api } from "../../api/client";
import { CronTask, SyncLogItem } from "../../types";
import { Button } from "../../components/ui/Button";
import { Card, Badge } from "../../components/ui/Card";

const taskLabels: Record<string, string> = {
  nav: "正式净值同步",
  dividend: "分红数据同步",
  profile: "基金资料更新",
  calendar: "交易日历同步",
  missing: "净值缺失检查",
  backup: "数据库备份",
  all: "全部同步",
};

export default function SyncPage() {
  const [logs, setLogs] = useState<SyncLogItem[]>([]);
  const [cronTasks, setCronTasks] = useState<CronTask[]>([]);
  const [running, setRunning] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const load = () => {
    api.get<SyncLogItem[]>("/api/sync/logs?limit=200").then(setLogs).catch((e) => setError(e.message));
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
          <span className="text-xs text-slate-400">按时间倒序 · 最近 {logs.length} 条，可上下滑动查看历史</span>
        </div>
        {/* 固定高度区域，内容超出可滚动 */}
        <div className="h-[36rem] space-y-1 overflow-y-auto pr-1">
          {logs.map((s) => (
            <div key={s.id} className="border-b border-slate-100 py-2 last:border-0 dark:border-slate-800">
              <div className="flex items-center gap-3">
                <span className="w-20 shrink-0 font-mono text-xs text-slate-400">
                  {fmtShort(s.created_at)}
                </span>
                <span className="text-sm font-medium">{taskLabels[s.task] || s.task}</span>
                <Badge color={s.failed ? "red" : "green"}>{s.failed ? "失败" : "正常"}</Badge>
              </div>
              <div
                className={`mt-0.5 break-all pl-[5.75rem] text-xs leading-relaxed ${
                  s.failed ? "text-red-600 dark:text-red-400" : "text-slate-500"
                }`}
              >
                {s.message}
              </div>
            </div>
          ))}
          {logs.length === 0 && <div className="text-slate-400">暂无同步记录</div>}
        </div>
      </Card>
    </div>
  );
}
