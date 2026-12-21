import { request } from "../../../utils/request";
import type { McpCredential } from "../types/creative";

// ListMcpCredentials loads connection metadata without exposing existing secrets.
export async function listMcpCredentials() {
  return (await request.get<{ items: McpCredential[] }>("/mcp/tokens")).items;
}

// CreateMcpCredential issues a named credential whose secret is displayed once.
export function createMcpCredential(name: string) {
  return request.post<{ credential: McpCredential; token: string }>("/mcp/tokens", { name });
}

// RevokeMcpCredential removes access for one named MCP connection.
export function revokeMcpCredential(id: string) {
  return request.delete(`/mcp/tokens/${encodeURIComponent(id)}`);
}
