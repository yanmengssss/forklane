import { request } from "../../../utils/request";

export interface SessionUser {
  userId: string;
  name?: string;
  email?: string;
}

// GetSession restores the account associated with the current browser cookie.
export async function getSession() {
  return (await request.get<{ user: SessionUser }>("/auth/me")).user;
}

// Login exchanges an issued email and password for an HTTP-only session.
export async function login(email: string, password: string) {
  const data = await request.post<{ user: SessionUser }>("/auth/login", {
    email: email.trim(),
    password,
  });
  return data.user;
}

// Logout revokes only this browser's session.
export async function logout() {
  await request.post<Record<string, never>>("/auth/logout", {});
}
