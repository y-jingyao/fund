import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { Layout } from "./layouts/Layout";
import LoginPage from "./pages/login/LoginPage";
import DashboardPage from "./pages/dashboard/DashboardPage";
import FundsPage from "./pages/funds/FundsPage";
import FundDetailPage from "./pages/funds/FundDetailPage";
import HoldingsPage from "./pages/holdings/HoldingsPage";
import TransactionsPage from "./pages/transactions/TransactionsPage";
import SyncPage from "./pages/sync/SyncPage";
import LogsPage from "./pages/logs/LogsPage";
import SettingsPage from "./pages/settings/SettingsPage";

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<Layout />}>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/funds" element={<FundsPage />} />
          <Route path="/funds/:id" element={<FundDetailPage />} />
          <Route path="/holdings" element={<HoldingsPage />} />
          <Route path="/transactions" element={<TransactionsPage />} />
          <Route path="/sync" element={<SyncPage />} />
          <Route path="/logs" element={<LogsPage />} />
          <Route path="/settings" element={<SettingsPage />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}
