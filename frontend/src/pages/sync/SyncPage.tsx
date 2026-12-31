import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../../api/client";
import { CronTask, SYNC_TASK_LABELS, SyncStatus } from "../../types";
import { Button } from "../../components/ui/Button";
import { Card, Badge } from "../../components/ui/Card";
import { fmtDateTime } from "../../utils/format";

const taskDescriptions: Record<string, string> = {
  nav: "同步所有持仓及待确认交易基金的正式净值（货币基金同步万份收益）",
  dividend: "同步各基金的分红记录（每份分红、登记日、发放日）",
  profile: "更新基金基本资料：基金公司、经理、类型、成立日期等",
  calendar: "同步 A 股交易日历（用于 T 日判断与确认日推算）",
  missing: "检查持仓基金净值是否缺失、待确认交易的 T 日净值是否缺失",
  backup: "备份 SQLite 数据库，保留最近 7 份",
  all: "依次执行：交易日历、资料更新、净值同步、分红同步、缺失检查",
};

const statusKeyLabels: Record<string, string> = {
  "sync:global:last": "正式净值同步",
  "sync:global:error": "正式净值同步（全局错误）",
  "sync:dividend:last": "分红数据同步",
  "sync:profile:last": "基金资料更新",
  "sync:calendar:last": "交易日历同步",
  "sync:missing:last": "净值缺失检查",
  "sync:backup:last": "数据库备份",
};

export default function SyncPage() {
  const [status, setStatus] = useState<SyncStatus[]>([]);
  const [cronTasks, setCronTasks] = useState<CronTask[]>([]);
  const [running, setRunning] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const load = () => {
    api.get<SyncStatus[]>("/api/sync/status").then(setStatus).catch((e) => setError(e.message));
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
      setMessage(`${SYNC_TASK_LABELS[task]}完成，详情见日志页`);
      load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setRunning("");
    }
  };

  const isFailed = (v: string) => v.startsWith("失败") || v.startsWith("部分失败");
  // 各任务最近一次运行状态（不含单只基金逐次记录，完整历史见日志页）
  const latestStatus = status
    .filter((s) => !s.key.startsWith("sync:nav:"))
    .sort((a, b) => new Date(b.updated_at).getTime() - new Date(a.updated_at).getTime());

  return (
    <div className="space-y-4">
      <h1 className="text-xl font-bold">数据同步</h1>
      {error && <div className="rounded-md bg-red-50 p-3 text-sm text-red-600 dark:bg-red-900/30 dark:text-red-400">{error}</div>}
      {message && <div className="rounded-md bg-green-50 p-3 text-sm text-green-700 dark:bg-green-900/30 dark:text-green-400">{message}</div>}

      <Card>
        <h3 className="mb-3 text-sm font-medium">手动同步</h3>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {(Object.keys(SYNC_TASK_LABELS) as string[]).map((task) => (
            <div
              key={task}
              className="flex flex-col justify-between rounded-md border border-slate-200 p-3 dark:border-slate-700"
            >
              <div>
                <div className="text-sm font-medium">{SYNC_TASK_LABELS[task]}</div>
                <div className="mt-1 text-xs leading-relaxed text-slate-500">{taskDescriptions[task]}</div>
              </div>
              <Button
                variant={task === "all" ? "default" : "outline"}
                size="sm"
                disabled={running !== ""}
                onClick={() => run(task)}
                className="mt-3 self-start"
              >
                {running === task ? "执行中..." : `执行${SYNC_TASK_LABELS[task]}`}
              </Button>
            </div>
          ))}
        </div>
      </Card>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-medium">定时任务（北京时间）</h3>
            <Link to="/settings" className="text-xs text-blue-600 hover:underline dark:text-blue-400">
              在设置中修改
            </Link>
          </div>
          <div className="space-y-2">
            {cronTasks.map((t) => (
              <div key={t.name} className="flex items-center justify-between border-b border-slate-100 py-1.5 text-sm last:border-0 dark:border-slate-800">
                <span>{t.label}</span>
                <span className="font-mono text-xs text-slate-500">{t.time}</span>
              </div>
            ))}
            {cronTasks.length === 0 && <div className="text-xs text-slate-400">加载中…</div>}
          </div>
        </Card>

        <Card>
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-medium">最近同步结果</h3>
            <Link to="/logs" className="text-xs text-blue-600 hover:underline dark:text-blue-400">
              查看完整日志 →
            </Link>
          </div>
          <div className="space-y-2">
            {latestStatus.map((s) => (
              <div key={s.key} className="border-b border-slate-100 pb-2 last:border-0 dark:border-slate-800">
                <div className="flex items-center gap-2">
                  <span className="text-sm">{statusKeyLabels[s.key] || s.key}</span>
                  <Badge color={isFailed(s.value) ? "red" : "green"}>{isFailed(s.value) ? "失败" : "正常"}</Badge>
                  <span className="ml-auto text-xs text-slate-400">{fmtDateTime(s.updated_at)}</span>
                </div>
                <div
                  className={`mt-0.5 line-clamp-2 break-all text-xs ${
                    isFailed(s.value) ? "text-red-600 dark:text-red-400" : "text-slate-500"
                  }`}
                  title={s.value}
                >
                  {s.value}
                </div>
              </div>
            ))}
            {latestStatus.length === 0 && <div className="text-xs text-slate-400">暂无同步记录</div>}
          </div>
        </Card>
      </div>
    </div>
  );
}
