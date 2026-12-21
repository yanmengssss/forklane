import { useEffect, useState } from "react";
import { Input } from "../../../../components/ui/input";
import { Label } from "../../../../components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "../../../../components/ui/select";
import type { Option } from "../../types/timeline";

type Numeric = { label: string; value: number; min?: number; max: number; set: (n: number) => void };

// NumericField allows incomplete typing until blur, then commits a bounded integer.
export function NumericField({ label, value, min = 0, max, set }: Numeric) {
  const [draft, change] = useState(String(value));
  useEffect(() => change(String(value)), [value]);
  // Commit updates numeric inputs as one undoable operation.
  function commit() {
    const next = draft.trim() ? Math.min(max, Math.max(min, Math.round(Number(draft)))) : value;
    change(String(next));
    if (next !== value) set(next);
  }
  return (
    <Label>
      {label}
      <Input
        type="number"
        placeholder={String(value)}
        min={min}
        max={max}
        value={draft}
        onChange={(e) => change(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") e.currentTarget.blur();
        }}
        onBlur={commit}
      />
    </Label>
  );
}

// ChoiceField provides a labeled shadcn select with a compact dark popup.
export function ChoiceField({
  label,
  value,
  options,
  set,
}: {
  label: string;
  value: string;
  options: readonly Option[];
  set: (v: string) => void;
}) {
  return (
    <Label>
      {label}
      <Select value={value} onValueChange={set}>
        <SelectTrigger aria-label={label}>
          <SelectValue placeholder={"选择" + label} />
        </SelectTrigger>
        <SelectContent className="border-white/10 bg-[#1c2540] text-slate-100">
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Label>
  );
}
