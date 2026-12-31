import { useEffect, useState } from "react";
import { NavLink, Outlet, useNavigate } from "react-router-dom";
import { api } from "../api/client";
import { VersionInfo } from "../types";

const navItems = [
  { to: "/", label: "总览" },
  { to: "/funds", label: "基金" },
  { to: "/holdings", label: "持仓" },
  { to: "/transactions", label: "交易" },
  { to: "/sync", label: "同步" },
  { to: "/logs", label: "日志" },
  { to: "/settings", label: "设置" },
];

function getInitialDark(): boolean {
  const saved = localStorage.getItem("theme");
  if (saved) return saved === "dark";
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
}

export function Layout() {
  const navigate = useNavigate();
  const [dark, setDark] = useState(getInitialDark);
  const [menuOpen, setMenuOpen] = useState(false);
  const [latestVersion, setLatestVersion] = useState("");

  useEffect(() => {
    document.documentElement.classList.toggle("dark", dark);
    localStorage.setItem("theme", dark ? "dark" : "light");
  }, [dark]);

  useEffect(() => {
    api
      .get<VersionInfo>("/api/system/version")
      .then((v) => {
        if (v.has_update && v.latest) setLatestVersion(v.latest);
      })
      .catch(() => {});
  }, []);

  const logout = async () => {
    await api.post("/api/auth/logout");
    navigate("/login");
  };

  const themeBtn = (
    <button
      onClick={() => setDark((d) => !d)}
      className="rounded p-1 text-base hover:bg-slate-100 dark:hover:bg-slate-800"
      title={dark ? "切换亮色" : "切换暗色"}
    >
      {dark ? "☀️" : "🌙"}
    </button>
  );

  const navLinkCls = ({ isActive }: { isActive: boolean }) =>
    `rounded-md px-3 py-2 text-sm whitespace-nowrap ${
      isActive
        ? "bg-slate-900 text-white dark:bg-slate-100 dark:text-slate-900"
        : "text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
    }`;

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      {/* 移动端顶栏 */}
      <header className="flex items-center justify-between border-b border-slate-200 bg-white px-4 py-3 dark:border-slate-700 dark:bg-slate-900 md:hidden">
        <span className="text-lg font-bold">基金投资</span>
        <div className="flex items-center gap-2">
          {themeBtn}
          <button
            onClick={() => setMenuOpen((o) => !o)}
            className="rounded p-1.5 hover:bg-slate-100 dark:hover:bg-slate-800"
            aria-label="菜单"
          >
            <svg width="20" height="20" viewBox="0 0 20 20" fill="currentColor">
              <rect y="3" width="20" height="2" rx="1" />
              <rect y="9" width="20" height="2" rx="1" />
              <rect y="15" width="20" height="2" rx="1" />
            </svg>
          </button>
        </div>
      </header>
      {/* 移动端下拉导航 */}
      {menuOpen && (
        <nav className="flex flex-col gap-1 border-b border-slate-200 bg-white p-2 dark:border-slate-700 dark:bg-slate-900 md:hidden">
          {navItems.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === "/"}
              className={navLinkCls}
              onClick={() => setMenuOpen(false)}
            >
              {item.label}
            </NavLink>
          ))}
          {latestVersion && (
            <NavLink
              to="/settings"
              className="rounded-md px-3 py-2 text-sm text-green-600 hover:bg-slate-100 dark:text-green-400 dark:hover:bg-slate-800"
              onClick={() => setMenuOpen(false)}
            >
              发现新版本 {latestVersion}
            </NavLink>
          )}
          <button onClick={logout} className="px-3 py-2 text-left text-xs text-slate-400">
            退出登录
          </button>
        </nav>
      )}

      {/* 桌面端侧边栏 */}
      <aside className="hidden w-44 shrink-0 border-r border-slate-200 bg-white dark:border-slate-700 dark:bg-slate-900 md:block">
        <div className="flex items-center justify-between px-4 py-5">
          <span className="text-lg font-bold">基金投资</span>
          {themeBtn}
        </div>
        <nav className="flex flex-col gap-1 px-2">
          {navItems.map((item) => (
            <NavLink key={item.to} to={item.to} end={item.to === "/"} className={navLinkCls}>
              {item.label}
            </NavLink>
          ))}
        </nav>
        {latestVersion && (
          <div className="mt-6 px-4">
            <NavLink
              to="/settings"
              className="inline-block rounded-md bg-green-50 px-2 py-1 text-xs text-green-700 hover:bg-green-100 dark:bg-green-900/40 dark:text-green-300"
            >
              发现新版本 {latestVersion}
            </NavLink>
          </div>
        )}
        <div className="mt-8 px-4">
          <button
            onClick={logout}
            className="text-xs text-slate-400 hover:text-slate-600 dark:hover:text-slate-200"
          >
            退出登录
          </button>
        </div>
      </aside>

      <main className="min-w-0 flex-1 overflow-auto p-3 md:p-6">
        <Outlet />
      </main>
    </div>
  );
}
