import { useRef } from "react";
import { TabHighlight } from "@/ui/TabHighlight";
import { cn } from "@/ui/utils";

/**
 * The tab list of a page's views (WAI-ARIA tabs): arrows, Home and End move and select. The caller keeps the
 * selection (in the URL) and renders the panel. Ids are `<idPrefix>-tab-<id>` for a tab and `<idPrefix>-panel-<id>`
 * for its panel, or `panelId` when all tabs share one panel.
 */
export function ViewTabs<T extends string>({
  tabs,
  active,
  onChange,
  label,
  idPrefix,
  panelId,
  className,
}: {
  tabs: readonly { id: T; label: string }[];
  active: T | undefined;
  onChange: (id: T) => void;
  label: string;
  idPrefix: string;
  panelId?: string;
  className?: string;
}) {
  const refs = useRef<Record<string, HTMLButtonElement | null>>({});
  const onKey = (e: React.KeyboardEvent, index: number) => {
    const step = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
    const edge = e.key === "Home" ? 0 : e.key === "End" ? tabs.length - 1 : null;
    const next = edge ?? (step ? (index + step + tabs.length) % tabs.length : null);
    if (next === null) return;
    e.preventDefault();
    onChange(tabs[next].id);
    refs.current[tabs[next].id]?.focus();
  };
  return (
    <div role="tablist" aria-label={label} className={cn("view-tabs", className)}>
      <TabHighlight active={active ?? ""} />
      {tabs.map((tab, i) => {
        const selected = tab.id === active;
        return (
          <button
            key={tab.id}
            ref={(el) => {
              refs.current[tab.id] = el;
            }}
            type="button"
            role="tab"
            id={`${idPrefix}-tab-${tab.id}`}
            aria-selected={selected}
            aria-controls={panelId ?? `${idPrefix}-panel-${tab.id}`}
            tabIndex={selected ? 0 : -1}
            onClick={() => onChange(tab.id)}
            onKeyDown={(e) => onKey(e, i)}
          >
            {tab.label}
          </button>
        );
      })}
    </div>
  );
}
