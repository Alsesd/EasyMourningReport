import { useState } from "react";
import { Input } from "@/ui/Input";
import { formatMoney, parseCents } from "../i18n";

/** An amount in hryvnias, held in cents; what is being typed stays as typed until the field is left. */
export function MoneyField({ label, cents, onChange }: { label: string; cents: number; onChange: (cents: number) => void }) {
  const [text, setText] = useState<string | null>(null);
  return (
    <span className="relative mt-1 block w-40">
      <Input
        aria-label={label}
        inputMode="decimal"
        placeholder="0.00"
        maxLength={13}
        className="figure pr-8"
        value={text ?? (cents ? formatMoney(cents) : "")}
        onChange={(e) => {
          const raw = e.target.value.replace(/[^0-9.,\s]/g, "");
          setText(raw);
          onChange(parseCents(raw));
        }}
        onBlur={() => setText(null)}
      />
      <span className="absolute right-3 top-1/2 -translate-y-1/2 text-sm text-text-muted" aria-hidden="true">₴</span>
    </span>
  );
}
