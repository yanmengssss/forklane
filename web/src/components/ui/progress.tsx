import type { ComponentProps } from "react";
import { Progress as ProgressPrimitive } from "radix-ui";
import { cn } from "cn";

// Progress renders an accessible shadcn progress bar using a percentage.
export function Progress({
  value,
  className,
  ...props
}: ComponentProps<typeof ProgressPrimitive.Root>) {
  return (
    <ProgressPrimitive.Root
      data-slot="progress"
      value={value}
      className={cn("relative h-1 w-full overflow-hidden rounded-full bg-accent", className)}
      {...props}
    >
      <ProgressPrimitive.Indicator
        data-slot="progress-indicator"
        className="h-full w-full bg-primary transition-transform"
        style={{ transform: "translateX(" + ((value ?? 0) - 100) + "%)" }}
      />
    </ProgressPrimitive.Root>
  );
}
