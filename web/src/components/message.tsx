import { toast } from "sonner";
import { Toaster as ShadToaster } from "./ui/sonner";

export const message = {
  // Success reports a completed operation.
  success: (content: string) => toast.success(content),
  // Error reports a failed operation.
  error: (content: string) => toast.error(content),
  // Warning reports a recoverable problem.
  warning: (content: string) => toast.warning(content),
  // Info reports a neutral operation update.
  info: (content: string) => toast.info(content),
  // Loading reports an operation in progress.
  loading: (content: string) => toast.loading(content),
};

// Toaster mounts the shadcn notification host once for the application.
export function Toaster() {
  return <ShadToaster position="top-center" richColors />;
}
