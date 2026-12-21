import { ApiError } from "../../../utils/request";

export type PendingManagementRequest<T> = { key: string; identity: string; input: T };

// PrepareManagementRequest preserves the original payload and retry key until its outcome is known.
export function prepareManagementRequest<T>(pending: PendingManagementRequest<T> | null, identity: string, input: T): PendingManagementRequest<T> {
  if (pending && pending.identity !== identity) throw new Error("上一次操作结果尚未确认，请先重试原操作");
  return pending || { key: crypto.randomUUID(), identity, input };
}

// IsDefinitiveManagementFailure recognizes rejected writes that are safe to replace with a new request.
export function isDefinitiveManagementFailure(error: unknown) {
  return error instanceof ApiError && error.status >= 400 && error.status < 500;
}
