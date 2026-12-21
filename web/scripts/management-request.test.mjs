import test from "node:test";
import assert from "node:assert/strict";
import { prepareManagementRequest, isDefinitiveManagementFailure } from "../src/modules/workspace/utils/managementRequest.ts";
import { ApiError } from "../src/utils/request.ts";

test("an uncertain restore replays its original revision and idempotency key", () => {
  const first = prepareManagementRequest(null, "project:old-revision", { baseRevisionId: "r1", revisionId: "old-revision" });
  const retry = prepareManagementRequest(first, "project:old-revision", { baseRevisionId: "r2", revisionId: "old-revision" });
  assert.equal(retry.key, first.key);
  assert.equal(retry.input.baseRevisionId, "r1");
  assert.throws(() => prepareManagementRequest(first, "project:another-revision", {}), /尚未确认/);
});

test("network and server failures retain a request until its outcome can be confirmed", () => {
  assert.equal(isDefinitiveManagementFailure(new ApiError("network", 0)), false);
  assert.equal(isDefinitiveManagementFailure(new ApiError("server", 500)), false);
  assert.equal(isDefinitiveManagementFailure(new ApiError("stale", 400)), true);
});
