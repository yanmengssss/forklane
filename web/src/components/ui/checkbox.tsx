import * as React from "react";
import { Check } from "lucide-react";
import { Checkbox as CheckboxPrimitive } from "radix-ui";
import { cn } from "cn";

// Checkbox renders an accessible shared checkbox control.
function Checkbox({ className, ...props }: React.ComponentProps<typeof CheckboxPrimitive.Root>) {
  return (
    <CheckboxPrimitive.Root data-slot="checkbox" className={cn("peer size-4 shrink-0 rounded border border-[#8291b7] bg-[#17213d] text-[#111a32] shadow-xs outline-none focus-visible:ring-2 focus-visible:ring-[#a99bff] disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:border-[#b9aaff] data-[state=checked]:bg-[#b9aaff]", className)} {...props}>
      <CheckboxPrimitive.Indicator data-slot="checkbox-indicator" className="flex items-center justify-center text-current"><Check className="size-3.5" /></CheckboxPrimitive.Indicator>
    </CheckboxPrimitive.Root>
  );
}

export { Checkbox };
