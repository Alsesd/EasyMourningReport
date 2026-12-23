/** A role's access as one level per area; the form keeps the plain list of permission codes underneath. */

import { useEffect, useId, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { AlertTriangle, ChevronDown } from "lucide-react";
import { accessApi } from "@/platform/access/api";
import { applyLevel, areaCodes, matchArea, permissionsOutsideAreas } from "@/platform/access/accessLevels";
import type { AccessAreaDTO, PermissionDTO } from "@/platform/api/types";
import { ukPlatform as uk } from "@/platform/i18n";
import { cn } from "@/ui/utils";

const t = uk.access.levels;
const SPECIAL = "special";

/** Undefined until loaded: the editor then falls back to the plain checkboxes. */
function useAccessAreas(): AccessAreaDTO[] | undefined {
  return useQuery({ queryKey: ["access", "areas"], queryFn: () => accessApi.accessAreas() }).data;
}

function groupByModule<T extends { module: string; module_title: string }>(items: T[]) {
  const groups = new Map<string, { title: string; items: T[] }>();
  for (const item of items) {
    const group = groups.get(item.module) ?? { title: item.module_title, items: [] };
    group.items.push(item);
    groups.set(item.module, group);
  }
  return [...groups.entries()];
}

const labelsOf = (permissions: PermissionDTO[], codes: string[]) => {
  const byCode = new Map(permissions.map((p) => [p.code, p.label]));
  return codes.map((c) => `«${byCode.get(c) ?? c}»`).join(", ");
};

function AreaRow({
  area,
  permissions,
  selected,
  locked,
  onChange,
  id,
}: {
  area: AccessAreaDTO;
  permissions: PermissionDTO[];
  selected: string[];
  locked: boolean;
  onChange: (codes: string[]) => void;
  id: string;
}) {
  const match = matchArea(area, selected);
  const ownOnly = (codes: Iterable<string>) =>
    [...codes].every((c) => permissions.find((p) => p.code === c)?.scope === "organisation");
  const ownDivision = ownOnly(areaCodes(area)) || (match.kind === "level" && ownOnly(match.level.codes));

  return (
    <div className="grid gap-2 py-3 sm:grid-cols-[minmax(0,1fr)_17rem] sm:items-center sm:gap-4">
      <div className="min-w-0">
        <label htmlFor={id} className="block text-sm font-medium text-text-main">{area.label}</label>
        <div id={`${id}-text`} className="text-xs text-text-muted">
          {match.kind === "special" ? (
            <p className="text-attention">{t.specialHolds(labelsOf(permissions, match.codes))}</p>
          ) : (
            <p>{match.kind === "level" ? match.level.description : area.description}</p>
          )}
          {ownDivision && <p>{t.ownDivision}</p>}
        </div>
      </div>
      <select
        id={id}
        aria-describedby={`${id}-text`}
        disabled={locked}
        value={match.kind === "level" ? match.level.key : match.kind === "special" ? SPECIAL : ""}
        onChange={(e) => onChange(applyLevel(area, selected, e.target.value || null))}
        className={cn(
          "h-11 w-full rounded-control border border-border bg-surface px-3 text-sm text-text-main disabled:opacity-70",
          match.kind === "none" && "text-text-muted",
          match.kind === "level" && "border-primary font-medium",
          match.kind === "special" && "border-attention text-attention",
        )}
      >
        <option value="">{t.none}</option>
        {match.kind === "special" && <option value={SPECIAL} disabled>{t.special}</option>}
        {area.levels.map((l) => (
          <option key={l.key} value={l.key}>{l.label}</option>
        ))}
      </select>
    </div>
  );
}

export function AccessPicker({
  permissions: all,
  scope,
  selected: codes,
  locked,
  onChange,
  idPrefix,
}: {
  permissions: PermissionDTO[];
  /** Only for a built-in administrator role, which holds every permission of one kind; other roles may hold any. */
  scope?: "platform" | "organisation";
  selected: string[];
  locked: boolean;
  onChange: (codes: string[]) => void;
  idPrefix: string;
}) {
  const areas = useAccessAreas();
  const extraId = useId();
  const permissions = useMemo(() => all.filter((p) => !scope || p.scope === scope), [all, scope]);
  const selected = locked ? permissions.map((p) => p.code) : codes;
  const exceptions = areas ? permissionsOutsideAreas(areas, permissions) : [];
  const heldExceptions = exceptions.filter((p) => selected.includes(p.code)).map((p) => p.code);
  const attention = heldExceptions.length > 0 || (areas ?? []).some((a) => matchArea(a, selected).kind === "special");
  // Opens by itself when there is something to see, and never closes by itself: a half-ticked set may become a level.
  const [open, setOpen] = useState(attention);
  useEffect(() => {
    if (attention) setOpen(true);
  }, [attention]);

  const checkbox = (p: PermissionDTO) => {
    const id = `${idPrefix}-${p.code}`;
    return (
      <label key={p.code} htmlFor={id} className="flex min-h-[44px] cursor-pointer items-start gap-3 py-1.5">
        <input
          id={id}
          type="checkbox"
          className="mt-1 h-4 w-4 shrink-0"
          disabled={locked}
          checked={selected.includes(p.code)}
          onChange={(e) => onChange(e.target.checked ? [...selected, p.code] : selected.filter((c) => c !== p.code))}
        />
        <span className="min-w-0">
          <span className="block text-sm text-text-main">{p.label}</span>
          {p.description && <span className="block text-xs text-text-muted">{p.description}</span>}
        </span>
      </label>
    );
  };
  const checkboxGroups = (items: PermissionDTO[]) =>
    groupByModule(items).map(([module, group]) => (
      <div key={module} className="space-y-1.5">
        <p className="text-sm font-medium text-text-muted">{group.title}</p>
        {group.items.map(checkbox)}
      </div>
    ));

  return (
    <fieldset className="min-w-0 space-y-3">
      <legend className="text-xs font-medium text-text-muted">{areas ? t.title : uk.access.permissionsLabel}</legend>
      {locked && <p className="text-xs text-text-muted">{uk.access.allPermissions}</p>}
      {!areas ? (
        checkboxGroups(permissions)
      ) : (
        <>
          {groupByModule(areas).map(([module, group]) => (
            <div key={module} role="group" aria-labelledby={`${idPrefix}-module-${module}`}>
              <p id={`${idPrefix}-module-${module}`} className="text-sm font-semibold text-text-main">{group.title}</p>
              <div className="divide-y divide-border">
                {group.items.map((area) => (
                  <AreaRow
                    key={area.key}
                    id={`${idPrefix}-area-${area.key}`}
                    area={area}
                    permissions={all}
                    selected={selected}
                    locked={locked}
                    onChange={onChange}
                  />
                ))}
              </div>
            </div>
          ))}
          <div className="rounded-control border border-border bg-surface">
            <button
              type="button"
              aria-expanded={open}
              aria-controls={extraId}
              onClick={() => setOpen(!open)}
              className="flex min-h-[44px] w-full items-center justify-between gap-3 rounded-control px-3 py-2 text-left"
            >
              <span className="min-w-0">
                <span className="block text-sm font-medium text-text-main">{t.extra}</span>
                <span className={cn("block text-xs", heldExceptions.length ? "text-attention" : "text-text-muted")}>
                  {heldExceptions.length ? t.extraHeld(labelsOf(permissions, heldExceptions)) : t.extraHint}
                </span>
              </span>
              <ChevronDown className={cn("h-4 w-4 shrink-0 text-text-muted", open && "rotate-180")} aria-hidden="true" />
            </button>
            <div id={extraId} hidden={!open} className="space-y-4 border-t border-border p-3">
              {open && (
                <>
                  {exceptions.length > 0 && (
                    <div
                      role="group"
                      aria-labelledby={`${extraId}-exceptions`}
                      aria-describedby={`${extraId}-warning`}
                      className="rounded-control border border-l-[3px] border-attention/40 bg-attention-soft px-3 py-2"
                    >
                      <p id={`${extraId}-exceptions`} className="flex items-center gap-2 text-sm font-medium text-attention">
                        <AlertTriangle className="h-4 w-4 shrink-0" aria-hidden="true" />
                        {t.exceptions}
                      </p>
                      <p id={`${extraId}-warning`} className="text-xs text-attention">{t.exceptionsWarning}</p>
                      {exceptions.map(checkbox)}
                    </div>
                  )}
                  <div role="group" aria-labelledby={`${extraId}-single`} className="space-y-3">
                    <div>
                      <p id={`${extraId}-single`} className="text-sm font-semibold text-text-main">{t.single}</p>
                      <p className="text-xs text-text-muted">{t.singleHint}</p>
                    </div>
                    {checkboxGroups(permissions.filter((p) => !exceptions.includes(p)))}
                  </div>
                </>
              )}
            </div>
          </div>
        </>
      )}
    </fieldset>
  );
}

/** What a role grants, for the role list: "area: level" per area, then the exceptions. */
export function AccessChips({ codes, labels }: { codes: string[]; labels: Map<string, string> }) {
  const areas = useAccessAreas() ?? [];
  const inAreas = new Set(areas.flatMap((a) => [...areaCodes(a)]));
  const chip = (key: string, text: string, warn: boolean) => (
    <span
      key={key}
      className={cn("rounded-control px-2 py-0.5 text-xs", warn ? "bg-attention-soft text-attention" : "bg-primary-soft text-primary")}
    >
      {text}
    </span>
  );
  return (
    <>
      {areas.map((area) => {
        const m = matchArea(area, codes);
        if (m.kind === "none") return null;
        return m.kind === "level"
          ? chip(area.key, t.chip(area.label, m.level.label), false)
          : chip(area.key, t.specialChip(area.label, m.codes.map((c) => labels.get(c) ?? c).join(", ")), true);
      })}
      {codes.filter((c) => !inAreas.has(c)).map((c) => chip(c, labels.get(c) ?? c, areas.length > 0))}
    </>
  );
}
