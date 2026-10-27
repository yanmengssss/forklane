import React from "react";
import { Button as ShadButton } from "./ui/button";
import { Input as ShadInput } from "./ui/input";
import { Textarea as ShadTextarea } from "./ui/textarea";
import { Dialog as ShadDialog, DialogContent, DialogTitle } from "./ui/dialog";

type ButtonProps = Omit<React.ComponentProps<typeof ShadButton>, "variant"> & {
  variant?: "primary" | "secondary" | "ghost";
};

// Button applies the app's existing variants to the shared shadcn button.
export function Button({
  variant = "secondary",
  className = "",
  ...props
}: ButtonProps) {
  return (
    <ShadButton
      variant={variant === "primary" ? "default" : variant}
      className={`ui-button ui-button--${variant} ${className}`}
      {...props}
    />
  );
}

// Input applies the app's existing field styling to the shadcn input.
export function Input(props: React.ComponentProps<typeof ShadInput>) {
  return (
    <ShadInput {...props} className={`ui-input ${props.className || ""}`} />
  );
}

// Textarea forwards its ref and app styling to the shadcn textarea.
export function Textarea(props: React.ComponentProps<typeof ShadTextarea>) {
  return (
    <ShadTextarea
      {...props}
      className={`ui-textarea ${props.className || ""}`}
    />
  );
}

// Dialog renders the app's modal content with shadcn focus and dismiss behavior.
export function Dialog({
  title,
  children,
  onClose,
  className = "",
}: {
  title: string;
  children: React.ReactNode;
  onClose: () => void;
  className?: string;
}) {
  return (
    <ShadDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent
        className={`dialog-card max-w-none gap-0 p-0 sm:max-w-none ${className}`}
        showCloseButton={false}
      >
        <header className="dialog-header">
          <DialogTitle>{title}</DialogTitle>
          <Button aria-label="关闭窗口" onClick={onClose}>
            关闭
          </Button>
        </header>
        {children}
      </DialogContent>
    </ShadDialog>
  );
}
