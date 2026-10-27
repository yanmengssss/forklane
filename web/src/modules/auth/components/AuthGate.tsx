import React, { useEffect, useState } from "react";
import { Button } from "../../../components/ui";
import { message } from "../../../components/message";
import { getSession, logout } from "../api/session";
import { WorkspacePage } from "../../workspace/pages/WorkspacePage";
import { clearImageCache } from "../../workspace/api/images";
import { clearLegacyBrowserData } from "../utils/clearLegacyBrowserData";
import type { SessionUser } from "../api/session";
import { ApiError, errorMessage } from "../../../utils/request";

// AuthGate opens the workspace only after verifying the server session.
export function AuthGate() {
  const [user, setUser] = useState<SessionUser | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // ReloadSession restores the authenticated user using the HTTP-only cookie.
  async function reloadSession() {
    setLoading(true);
    setError("");
    let redirecting = false;
    try {
      setUser(await getSession());
    } catch (failure) {
      if (failure instanceof ApiError && failure.status === 401) {
        redirecting = true;
        window.location.replace("/api/v1/auth/start");
      } else setError(errorMessage(failure));
      setUser(null);
    } finally {
      if (!redirecting) setLoading(false);
    }
  }

  // SignOut revokes the session and clears the visible workspace.
  async function signOut() {
    try {
      await logout();
      clearImageCache();
      setUser(null);
      window.location.assign("/api/v1/auth/start?logout=1");
    } catch (failure) {
      message.error(errorMessage(failure));
    }
  }

  useEffect(() => {
    if (typeof window !== "undefined")
      clearLegacyBrowserData(window.localStorage);
    reloadSession();
  }, []);
  if (loading) return <main className="session-page">正在验证登录</main>;
  if (error)
    return (
      <main className="session-page">
        <p>{error}</p>
        <Button onClick={reloadSession}>重试</Button>
      </main>
    );
  return user ? (
    <WorkspacePage key={user.userId} user={user} onLogout={signOut} />
  ) : (
    <main className="session-page">正在前往统一登录</main>
  );
}
