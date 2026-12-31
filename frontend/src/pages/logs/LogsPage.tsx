import { useEffect, useState } from "react";
import { api } from "../../api/client";
import {
  AccessLogItem,
  Paged,
  SYNC_TASK_LABELS,
  SYSTEM_LOG_CATEGORIES,
  SyncLogItem,
  SystemLogItem,
} from "../../types";
import { Button } from "../../components/ui/Button";
import { Card, Badge } from "../../components/ui/Card";
import { Select } from "../../components/ui/Input";
import { fmtDateTime } from "../../utils/format";

const PAGE_SIZE = 50;

type Tab = "sync" | "access" | "system";

const tabLabels: { key: Tab; label: string }[] = [
  { key: "sync", label: "同步日志" },
  { key: "access", label: "访问日志" },
  { key: "system", label: "系统日志" },
];

export default function LogsPage() {
  const [tab, setTab] = useState<Tab>("sync");
  const [page, setPage] = useState(0);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const [syncItems, setSyncItems] = useState<SyncLogItem[]>([]);
  const [accessItems, setAccessItems] = useState<AccessLogItem[]>([]);
  const [systemItems, setSystemItems] = useState<SystemLogItem[]>([]);

  // 过滤条件
  const [syncTask, setSyncTask] = useState("");
  const [syncFailed, setSyncFailed] = useState("");
  const [accessFailed, setAccessFailed] = useState("");
  const [sysCategory, setSysCategory] = useState("");

  const switchTab = (t: Tab) => {
    setTab(t);
    setPage(0);
  };

  const load = () => {
    setLoading(true);
    setError("");
    const params = new URLSearchParams({
      limit: String(PAGE_SIZE),
      offset: String(page * PAGE_SIZE),
    });
    let path = "/api/logs";
    if (tab === "sync") {
      if (syncTask) params.set("task", syncTask);
      if (syncFailed) params.set("failed", syncFailed);
    } else if (tab === "access") {
      path = "/api/logs/access";
      if (accessFailed) params.set("failed", accessFailed);
    } else {
      path = "/api/logs/system";
      if (sysCategory) params.set("category", sysCategory);
    }
    api
      .get<Paged<SyncLogItem | AccessLogItem | SystemLogItem>>(`${path}?${params}`)
      .then((res) => {
        const items = res.items || [];
        setTotal(res.total || 0);
        if (tab === "sync") setSyncItems(items as SyncLogItem[]);
        else if (tab === "access") setAccessItems(items as AccessLogItem[]);
        else setSystemItems(items as SystemLogItem[]);
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    load();
  }, [tab, page, syncTask, syncFailed, accessFailed, sysCategory]);

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const currentCount =
    tab === "sync" ? syncItems.length : tab === "access" ? accessItems.length : systemItems.length;

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold">日志</h1>
        <Button variant="outline" size="sm" onClick={load} disabled={loading}>
          {loading ? "加载中..." : "刷新"}
        </Button>
      </div>
      {error && <div className="rounded-md bg-red-50 p-3 text-sm text-red-600 dark:bg-red-900/30 dark:text-red-400">{error}</div>}

      <Card>
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex gap-1 text-xs">
            {tabLabels.map((t) => (
              <button
                key={t.key}
                onClick={() => switchTab(t.key)}
                className={`rounded px-3 py-1.5 ${
                  tab === t.key
                    ? "bg-slate-800 text-white dark:bg-slate-200 dark:text-slate-900"
                    : "bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300"
                }`}
              >
                {t.label}
              </button>
            ))}
          </div>
          <div className="ml-auto flex flex-wrap items-center gap-2">
            {tab === "sync" && (
              <>
                <Select
                  value={syncTask}
                  onChange={(e) => {
                    setSyncTask(e.target.value);
                    setPage(0);
                  }}
                  className="max-w-40"
                >
                  <option value="">全部任务</option>
                  {Object.entries(SYNC_TASK_LABELS)
                    .filter(([k]) => k !== "all")
                    .map(([k, v]) => (
                      <option key={k} value={k}>
                        {v}
                      </option>
                    ))}
                </Select>
                <Select
                  value={syncFailed}
                  onChange={(e) => {
                    setSyncFailed(e.target.value);
                    setPage(0);
                  }}
                  className="max-w-28"
                >
                  <option value="">全部状态</option>
                  <option value="0">正常</option>
                  <option value="1">失败</option>
                </Select>
              </>
            )}
            {tab === "access" && (
              <Select
                value={accessFailed}
                onChange={(e) => {
                  setAccessFailed(e.target.value);
                  setPage(0);
                }}
                className="max-w-32"
              >
                <option value="">全部状态</option>
                <option value="0">成功 (2xx/3xx)</option>
                <option value="1">错误 (4xx/5xx)</option>
              </Select>
            )}
            {tab === "system" && (
              <Select
                value={sysCategory}
                onChange={(e) => {
                  setSysCategory(e.target.value);
                  setPage(0);
                }}
                className="max-w-32"
              >
                <option value="">全部分类</option>
                {Object.entries(SYSTEM_LOG_CATEGORIES).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </Select>
            )}
          </div>
        </div>
        <div className="mt-2 text-xs text-slate-400">共 {total} 条记录 · 按时间倒序</div>
      </Card>

      <Card>
        <div className="space-y-1">
          {tab === "sync" &&
            syncItems.map((s) => (
              <div key={s.id} className="border-b border-slate-100 py-2 last:border-0 dark:border-slate-800">
                <div className="flex items-center gap-3">
                  <span className="w-32 shrink-0 font-mono text-xs text-slate-400">{fmtDateTime(s.created_at)}</span>
                  <span className="text-sm font-medium">{SYNC_TASK_LABELS[s.task] || s.task}</span>
                  <Badge color={s.failed ? "red" : "green"}>{s.failed ? "失败" : "正常"}</Badge>
                </div>
                <div
                  className={`mt-0.5 break-all pl-[9rem] text-xs leading-relaxed ${
                    s.failed ? "text-red-600 dark:text-red-400" : "text-slate-600 dark:text-slate-400"
                  }`}
                >
                  {s.message}
                </div>
              </div>
            ))}

          {tab === "access" &&
            accessItems.map((a) => (
              <div
                key={a.id}
                className="flex flex-wrap items-center gap-2 border-b border-slate-100 py-1.5 text-xs last:border-0 dark:border-slate-800"
              >
                <span className="w-32 shrink-0 font-mono text-slate-400">{fmtDateTime(a.created_at)}</span>
                <span className="w-16 shrink-0 font-mono font-medium">{a.method}</span>
                <span className="min-w-0 flex-1 break-all font-mono text-slate-700 dark:text-slate-300">{a.path}</span>
                <Badge color={a.status >= 400 ? "red" : "green"}>{a.status}</Badge>
                <span className="w-14 shrink-0 text-right font-mono text-slate-400">{a.latency_ms}ms</span>
                <span className="w-28 shrink-0 text-right font-mono text-slate-400">{a.ip}</span>
              </div>
            ))}

          {tab === "system" &&
            systemItems.map((s) => (
              <div
                key={s.id}
                className="flex items-center gap-3 border-b border-slate-100 py-2 text-sm last:border-0 dark:border-slate-800"
              >
                <span className="w-32 shrink-0 font-mono text-xs text-slate-400">{fmtDateTime(s.created_at)}</span>
                <Badge color={s.category === "update" ? "blue" : s.category === "auth" ? "slate" : "amber"}>
                  {SYSTEM_LOG_CATEGORIES[s.category] || s.category}
                </Badge>
                <span className="min-w-0 flex-1 break-all text-xs text-slate-600 dark:text-slate-400">{s.message}</span>
              </div>
            ))}

          {currentCount === 0 && !loading && (
            <div className="py-8 text-center text-sm text-slate-400">暂无日志记录</div>
          )}
        </div>
        {total > PAGE_SIZE && (
          <div className="mt-3 flex items-center justify-between border-t border-slate-100 pt-3 text-xs dark:border-slate-800">
            <Button variant="outline" size="sm" disabled={page <= 0 || loading} onClick={() => setPage((p) => p - 1)}>
              上一页
            </Button>
            <span className="text-slate-500">
              第 {page + 1} / {totalPages} 页
            </span>
            <Button
              variant="outline"
              size="sm"
              disabled={page + 1 >= totalPages || loading}
              onClick={() => setPage((p) => p + 1)}
            >
              下一页
            </Button>
          </div>
        )}
      </Card>
    </div>
  );
}
