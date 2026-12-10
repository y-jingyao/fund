import { FormEvent, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { api } from "../../api/client";
import { Button } from "../../components/ui/Button";
import { Input, Label } from "../../components/ui/Input";
import { Card } from "../../components/ui/Card";

export default function SettingsPage() {
  const [username, setUsername] = useState("");
  const [newUsername, setNewUsername] = useState("");
  const [oldPassword, setOldPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const navigate = useNavigate();

  useEffect(() => {
    api.get<{ username: string }>("/api/auth/me").then((u) => {
      setUsername(u.username);
      setNewUsername(u.username);
    });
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
      </div>
    </div>
  );
}
