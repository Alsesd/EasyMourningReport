/** The private ritual provider an order comes from: its tag, and the choice of it on the form. */

import { useRef } from "react";
import { Tag } from "lucide-react";
import { cn } from "@/ui/utils";
import type { OrderForm } from "../draft";
import { uk } from "../i18n";
import type { Provider } from "../types";

const t = uk.orders;

/** The provider's name as a tag; nothing for the division's own order. */
export function ProviderTag({ name, small }: { name: string; small?: boolean }) {
  if (!name) return null;
  return (
    <span className={cn("inline-flex max-w-full items-center gap-1.5 rounded-control bg-primary font-semibold text-primary-fg", small ? "px-1.5 py-0.5 text-xs" : "px-3 py-1.5 text-base")}>
      <Tag className={cn("shrink-0", small ? "h-3 w-3" : "h-4 w-4")} aria-hidden="true" />
      <span className="sr-only">{t.provider}: </span>
      <span className={small ? "truncate" : "wrap-anywhere"}>{name}</span>
    </span>
  );
}

/** One press per provider. Nothing at all where the administrator has listed none. */
export function ProviderPicker({ value, name, providers, onChange }: { value: number; name: string; providers: Provider[]; onChange: (p: { id: number; name: string }) => void }) {
  const group = useRef<HTMLDivElement>(null);
  if (providers.length === 0 && !value) return null;
  // The order keeps a provider that is no longer offered.
  const kept = value && !providers.some((p) => p.id === value) ? [{ id: value, name }] : [];
  const options = [{ id: 0, name: "" }, ...providers, ...kept];
  const current = Math.max(0, options.findIndex((p) => p.id === value));
  return (
    <div
      ref={group}
      role="radiogroup"
      aria-label={t.provider}
      className="flex flex-wrap gap-2"
      onKeyDown={(e) => {
        const step = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
        if (!step) return;
        e.preventDefault();
        const next = (current + step + options.length) % options.length;
        onChange(options[next]);
        group.current?.querySelectorAll<HTMLElement>('[role="radio"]')[next]?.focus();
      }}
    >
      {options.map((p, i) => (
        <button
          key={p.id}
          type="button"
          role="radio"
          aria-checked={i === current}
          tabIndex={i === current ? 0 : -1}
          onClick={() => onChange(p)}
          className={cn(
            "inline-flex min-h-touch max-w-full items-center gap-1.5 rounded-control border px-3 text-left text-sm font-medium transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2 focus-visible:ring-offset-page",
            i !== current ? "border-border bg-surface text-text-main hover:border-text-muted/50" : p.id ? "border-primary bg-primary text-primary-fg" : "border-primary bg-primary-soft text-primary",
          )}
        >
          {p.id > 0 && <Tag className="h-4 w-4 shrink-0" aria-hidden="true" />}
          <span className="wrap-anywhere">{p.id ? p.name : t.ownOrder}</span>
        </button>
      ))}
    </div>
  );
}

/** The top of the form: the choice, or on the later steps of a phone only the tag. */
export function ProviderRow({ form, update, providers, tagOnly }: { form: OrderForm; update: (change: (f: OrderForm) => OrderForm) => void; providers: Provider[]; tagOnly?: boolean }) {
  const { provider_id, provider } = form.details;
  if (tagOnly) return <ProviderTag name={provider} />;
  return (
    <ProviderPicker
      value={provider_id}
      name={provider}
      providers={providers}
      onChange={(p) => update((f) => ({ ...f, details: { ...f.details, provider_id: p.id, provider: p.name } }))}
    />
  );
}
