import React, { useEffect, useState } from "react";
import { Button } from "../../../components/ui";
import { message } from "../../../components/message";
import { getSession, logout, type SessionUser } from "../api/session";
import { LoginForm } from "./LoginForm";
import { WorkspacePage } from "../../workspace/pages/WorkspacePage";
import { clearImageCache } from "../../workspace/api/images";
import { clearLegacyBrowserData } from "../utils/clearLegacyBrowserData";
import {
  ApiError,
  errorMessage,
  sessionExpiredEvent,
} from "../../../utils/request";

// AuthGate opens the workspace only after verifying a Forklane session.
export function AuthGate() {
  const [user, setUser] = useState<SessionUser | null>(null);
  const [loading, setLoading] = useState(true);
  const [unavailable, setUnavailable] = useState(false);

  // CloseWorkspace removes account-specific previews when the browser loses access.
  function closeWorkspace() {
    clearImageCache();
    setUser(null);
  }

  // ReloadSession restores an existing session and keeps transport failures retryable.
  async function reloadSession(signal?: AbortSignal) {
    setLoading(true);
    setUnavailable(false);
    try {
      const current = await getSession();
      if (!signal?.aborted) setUser(current);
    } catch (failure) {
      if (signal?.aborted) return;
      if (!(failure instanceof ApiError && failure.status === 401)) {
        message.error(errorMessage(failure));
        setUnavailable(true);
      }
      closeWorkspace();
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }

  // SignOut keeps the current workspace open if revocation could not be confirmed.
  async function signOut() {
    try {
      await logout();
      closeWorkspace();
    } catch (failure) {
      if (failure instanceof ApiError && failure.status === 401)
        closeWorkspace();
      else message.error(errorMessage(failure));
    }
  }

  useEffect(() => {
    const controller = new AbortController();
    clearLegacyBrowserData(window.localStorage);
    void reloadSession(controller.signal);
    return () => controller.abort();
  }, []);

  useEffect(() => {
    if (!user) return;
    window.addEventListener(sessionExpiredEvent, closeWorkspace);
    return () =>
      window.removeEventListener(sessionExpiredEvent, closeWorkspace);
  }, [user]);

  if (loading)
    return (
      <main className="session-page" role="status">
        正在打开工作台
      </main>
    );
  if (unavailable)
    return (
      <main className="session-page">
        <p>暂时无法连接工作台</p>
        <Button onClick={() => reloadSession()}>重试</Button>
      </main>
    );
  return user ? (
    <WorkspacePage key={user.userId} user={user} onLogout={signOut} />
  ) : (
    <LoginForm onLogin={setUser} />
  );
}
