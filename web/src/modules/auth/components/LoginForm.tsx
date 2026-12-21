import React, { useState } from "react";
import { ArrowRight, Eye, EyeOff, LoaderCircle } from "lucide-react";
import { Button, Input } from "../../../components/ui";
import { Card, CardContent, CardHeader } from "../../../components/ui/card";
import { Label } from "../../../components/ui/label";
import { message } from "../../../components/message";
import { errorMessage } from "../../../utils/request";
import { login, type SessionUser } from "../api/session";

// LoginForm signs in with an administrator-issued account without retaining the password.
export function LoginForm({
  onLogin,
}: {
  onLogin: (user: SessionUser) => void;
}) {
  const [pending, setPending] = useState(false);
  const [visible, setVisible] = useState(false);

  // Submit sends the form once and leaves the inputs available for corrections.
  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (pending) return;
    const data = new FormData(event.currentTarget);
    setPending(true);
    try {
      onLogin(
        await login(String(data.get("email")), String(data.get("password"))),
      );
    } catch (failure) {
      message.error(errorMessage(failure));
    } finally {
      setPending(false);
    }
  }

  return (
    <main className="session-page login-page">
      <svg
        className="login-branches"
        viewBox="0 0 1440 800"
        preserveAspectRatio="xMidYMid slice"
        aria-hidden="true"
      >
        <g fill="none" stroke="currentColor" strokeWidth="1.5">
          <path d="M-40 401H230C350 401 350 246 470 246H980C1100 246 1100 106 1220 106H1480" />
          <path d="M230 401C350 401 350 555 470 555H978C1098 555 1098 695 1218 695H1480" />
          <path d="M-40 110H4C120 110 120 246 236 246H470M978 555C1098 555 1098 394 1218 394H1480" />
        </g>
        <g fill="var(--background)" stroke="currentColor" strokeWidth="2">
          <circle cx="230" cy="401" r="7" />
          <circle cx="470" cy="246" r="6" />
          <circle cx="1218" cy="394" r="7" />
          <circle cx="978" cy="555" r="6" />
        </g>
      </svg>
      <Card className="login-card relative w-full max-w-[424px]">
        <CardHeader className="gap-0">
          <div className="flex items-center gap-2 text-xl font-semibold tracking-tight">
            <img src="/forklane.svg" width="28" height="28" alt="" />
            Forklane
          </div>
          <h1 className="pt-8 text-2xl font-semibold">登录创作工作台</h1>
          <p className="pt-2 text-sm text-muted-foreground">
            请使用管理员分配的邮箱和密码。
          </p>
        </CardHeader>
        <CardContent>
          <form onSubmit={submit} className="grid gap-6" aria-busy={pending}>
            <div className="grid gap-3">
              <Label htmlFor="login-email">邮箱</Label>
              <Input
                id="login-email"
                type="email"
                name="email"
                autoComplete="username"
                autoCapitalize="none"
                placeholder="请输入邮箱"
                required
                maxLength={254}
              />
            </div>
            <div className="grid gap-3">
              <Label htmlFor="login-password">密码</Label>
              <div className="relative">
                <Input
                  id="login-password"
                  type={visible ? "text" : "password"}
                  name="password"
                  autoComplete="current-password"
                  placeholder="请输入密码"
                  required
                />
                <Button
                  type="button"
                  variant="ghost"
                  className="login-reveal"
                  aria-label={visible ? "隐藏密码" : "显示密码"}
                  onClick={() => setVisible(!visible)}
                >
                  {visible ? <EyeOff /> : <Eye />}
                </Button>
              </div>
            </div>
            <Button
              type="submit"
              variant="primary"
              className="login-submit mt-1"
              disabled={pending}
            >
              {pending ? (
                <>
                  正在登录
                  <LoaderCircle className="animate-spin" />
                </>
              ) : (
                <>
                  登录
                  <ArrowRight />
                </>
              )}
            </Button>
          </form>
        </CardContent>
      </Card>
    </main>
  );
}
