import React from "react";
import { createRoot } from "react-dom/client";
import "@xyflow/react/dist/style.css";
import "./styles/tailwind.css";
import "./styles/base.css";
import "./styles/canvas.css";
import "./styles/nodes.css";
import "./styles/starter.css";
import "./styles/playtest.css";
import "./styles/panels.css";
import "./styles/assistant.css";
import "./styles/run-progress.css";
import "./styles/deliverable.css";
import "./styles/auth.css";
import "./styles/starfield.css";
import "./styles/starfield-content.css";
import "./styles/project-overview.css";
import "./styles/restore-dialog.css";
import { Toaster } from "./components/message";
import { AuthGate } from "./modules/auth/components/AuthGate";

createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <AuthGate />
    <Toaster />
  </React.StrictMode>,
);
