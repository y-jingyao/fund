import { useEffect, useState } from "react";
import { api } from "../../api/client";
import { SYNC_TASK_LABELS, SyncLogItem, SyncLogPage } from "../../types";
import { Button } from "../../components/ui/Button";
import { Card, Badge } from "../../components/ui/Card";
import { Select } from "../../components/ui/Input";
import { fmtDateTime } from "../../utils/format";

const PAGE_SIZE = 50;

export default function LogsPage() {
  const [items, setItems] = useState<SyncLogItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(0);
  const [task, setTask] = useState("");
  const [status, setStatus] = useState(""); // "" 全部 / "0" 正常 / "1" 失败
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const load = () => {
    setLoading(true);
    setError("");
    const params = new URLSearchParams({
      limit: String(PAGE_SIZE),
      offset: String(page * PAGE_SIZE),
    });
    if (task) params.set("task", task);
    if (status) params.set("failed", status);
    api
      .get<SyncLogPage>(`/api/logs?${params}`)
      .then((res) => {
        setItems(res.items || []);
        setTotal(res.total || 0);
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    load();
  }, [page, task, status]);

  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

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
          <Select
            value={task}
            onChange={(e) => {
              setTask(e.target.value);
              setPage(0);
            }}
            className="max-w-44"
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
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setPage(0);
            }}
            className="max-w-32"
          >
            <option value="">全部状态</option>
            <option value="0">正常</option>
            <option value="1">失败</option>
          </Select>
          <span className="ml-auto text-xs text-slate-400">共 {total} 条记录 · 按时间倒序</span>
        </div>
      </Card>

      <Card>
        <div className="space-y-1">
          {items.map((s) => (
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
          {items.length === 0 && !loading && (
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
