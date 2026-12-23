/** Choose a place of the dispatcher's list: a native select grouped by kind (active places plus the current one). */

import { uk } from "@/modules/transport/i18n";
import type { Place, PlaceKind } from "@/modules/transport/types";
import { Select } from "@/ui/Select";

const t = uk.transport;

export function PlaceSelect({
  id,
  places,
  kinds,
  value,
  onChange,
  placeholder,
  invalid,
  includeInactive,
  describedBy,
}: {
  id: string;
  places: Place[];
  kinds: PlaceKind[];
  value: number | null;
  onChange: (place: Place | null) => void;
  placeholder: string;
  invalid?: boolean;
  /** Override: inactive places can be chosen too (marked). */
  includeInactive?: boolean;
  describedBy?: string;
}) {
  const usable = places.filter((p) => kinds.includes(p.kind) && (p.active || includeInactive || p.id === value));
  const groups = kinds.map((k) => ({ k, items: usable.filter((p) => p.kind === k) })).filter((g) => g.items.length > 0);
  const option = (p: Place) => (
    <option key={p.id} value={p.id}>
      {p.name}
      {p.active ? "" : ` (${t.placeInactive})`}
    </option>
  );
  return (
    <Select
      id={id}
      value={value === null ? "" : String(value)}
      aria-invalid={invalid || undefined}
      aria-describedby={describedBy}
      onChange={(e) => onChange(places.find((p) => String(p.id) === e.target.value) ?? null)}
    >
      <option value="">{placeholder}</option>
      {groups.length === 1 ? groups[0].items.map(option) : groups.map((g) => <optgroup key={g.k} label={t.placeGroups[g.k]}>{g.items.map(option)}</optgroup>)}
    </Select>
  );
}
