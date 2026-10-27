import { request } from "../../../utils/request";

export interface SessionUser {
  userId: string;
  name?: string;
  email?: string;
}

// GetSession loads the authenticated user from the server cookie.
export async function getSession() {
  return (await request.get<{ user: SessionUser }>("/auth/me")).user;
}

// Logout revokes the current server session.
export async function logout() {
  await request.post<Record<string, never>>("/auth/logout", {});
}
