import { useState } from "react";
import { CreativeWorkspacePanel } from "./CreativeWorkspacePanel";
import { McpConnectionsDialog } from "./McpConnectionsDialog";
import { ProjectManagementDialog } from "./ProjectManagementDialog";
import type { useServerProjects } from "../utils/useServerProjects";

type Props = Omit<React.ComponentProps<typeof CreativeWorkspacePanel>, "onConnections" | "onManageProject"> & {
  server: ReturnType<typeof useServerProjects>;
};

// WorkspaceIntegrations binds project management and MCP connections to the existing editor.
export function WorkspaceIntegrations({ server, ...assistant }: Props) {
  const [connectionsOpen, setConnectionsOpen] = useState(false);
  const [managementOpen, setManagementOpen] = useState(false);
  return <>
    <CreativeWorkspacePanel {...assistant} onConnections={() => setConnectionsOpen(true)} onManageProject={() => setManagementOpen(true)} />
    <McpConnectionsDialog open={connectionsOpen} onOpenChange={setConnectionsOpen} />
    <ProjectManagementDialog open={managementOpen} onOpenChange={setManagementOpen} project={assistant.project}
      onBeforeAction={server.save} savedSnapshot={server.savedSnapshot} onAdopt={server.adoptProject} />
  </>;
}
