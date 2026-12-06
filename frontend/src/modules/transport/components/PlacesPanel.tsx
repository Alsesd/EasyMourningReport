/**
 * The «Місця» tab (dispatcher): mourning houses, morgues and cemeteries that orders choose from.
 * Grouped by kind; add, edit the name, address and note, take out of work and back (places are never deleted).
 */

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, Landmark, Pencil, Plus } from "lucide-react";
import { ApiError } from "@/platform/api/client";
import { transportApi } from "@/modules/transport/api";
import { uk } from "@/modules/transport/i18n";
import type { Place, PlaceKind } from "@/modules/transport/types";
import { Button } from "@/ui/Button";
import { useConfirm } from "@/ui/ConfirmDialog";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/ui/Dialog";
import { Input } from "@/ui/Input";
import { LedgerSection } from "@/ui/LedgerSection";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import { cn } from "@/ui/utils";

const t = uk.transport;
export const PLACE_KINDS: PlaceKind[] = ["mourning_house", "morgue", "cemetery"];

const selectClass = "h-11 w-full rounded-control border border-border bg-surface px-3 text-[0.9375rem] text-text-main";

function placeError(err: Error): string {
  return err instanceof ApiError && err.status === 409 ? t.placeDuplicate : err.message;
}

function Field({ id, label, children }: { id: string; label: string; children: React.ReactNode }) {
  return (
    <div>
      <label htmlFor={id} className="mb-1.5 block text-sm font-medium text-text-main">
        {label}
      </label>
      {children}
    </div>
  );
}

/** Name, address and note of a place (shared by the add form and the edit dialog). */
function PlaceFields({ prefix, name, address, note, onChange }: { prefix: string; name: string; address: string; note: string; onChange: (patch: { name?: string; address?: string; note?: string }) => void }) {
  return (
    <>
      <Field id={`${prefix}-name`} label={t.placeName}>
        <Input id={`${prefix}-name`} value={name} maxLength={200} onChange={(e) => onChange({ name: e.target.value })} />
      </Field>
      <Field id={`${prefix}-address`} label={t.placeAddress}>
        <Input id={`${prefix}-address`} value={address} maxLength={300} onChange={(e) => onChange({ address: e.target.value })} />
      </Field>
      <Field id={`${prefix}-note`} label={t.placeNote}>
        <Input id={`${prefix}-note`} value={note} maxLength={300} onChange={(e) => onChange({ note: e.target.value })} />
      </Field>
    </>
  );
}

const nameOk = (name: string) => name.trim().length >= 2 && name.trim().length <= 200;

function EditPlaceForm({ place, onDone }: { place: Place; onDone: (saved: Place) => void }) {
  const [form, setForm] = useState({ name: place.name, address: place.address, note: place.note });
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const save = useMutation({
    mutationFn: () => transportApi.updatePlace(place.id, { name: form.name.trim(), address: form.address.trim(), note: form.note.trim() }),
    onSuccess: onDone,
    onError: (err: Error) => setMessage({ text: placeError(err), kind: "err" }),
  });
  return (
    <form
      className="space-y-4"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (!nameOk(form.name)) return setMessage({ text: t.placeNameNeed, kind: "err" });
        setMessage(null);
        save.mutate();
      }}
    >
      <p className="text-sm text-text-muted">{t.placeKinds[place.kind]}</p>
      <Notice message={message} onDismiss={() => setMessage(null)} dismissLabel={uk.common.close} />
      <PlaceFields prefix="place-edit" {...form} onChange={(patch) => setForm((f) => ({ ...f, ...patch }))} />
      <Button type="submit" className="w-full sm:w-auto" disabled={save.isPending}>
        {save.isPending ? t.saving : uk.common.save}
      </Button>
    </form>
  );
}

export function PlacesPanel() {
  const queryClient = useQueryClient();
  const { ask, dialog } = useConfirm(uk.common.cancel);
  const places = useQuery({ queryKey: ["transport", "places"], queryFn: () => transportApi.places() });
  const [form, setForm] = useState({ kind: "mourning_house" as PlaceKind, name: "", address: "", note: "" });
  const [tried, setTried] = useState(false);
  const [editing, setEditing] = useState<Place | null>(null);
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const refresh = () => queryClient.invalidateQueries({ queryKey: ["transport"] });

  const add = useMutation({
    mutationFn: () => transportApi.addPlace({ kind: form.kind, name: form.name.trim(), address: form.address.trim(), note: form.note.trim() }),
    onSuccess: () => {
      setForm((f) => ({ ...f, name: "", address: "", note: "" }));
      setTried(false);
      setMessage({ text: t.placeAdded, kind: "ok" });
      void refresh();
    },
    onError: (err: Error) => setMessage({ text: placeError(err), kind: "err" }),
  });
  const toggle = useMutation({
    mutationFn: (p: Place) => transportApi.updatePlace(p.id, { active: !p.active }),
    onSuccess: () => {
      setMessage({ text: t.placeUpdated, kind: "ok" });
      void refresh();
    },
    onError: (err: Error) => setMessage({ text: err.message, kind: "err" }),
  });

  const items = places.data?.items ?? [];
  return (
    <div className="space-y-8">
      <Notice message={message} onDismiss={() => setMessage(null)} dismissLabel={uk.common.close} />

      <LedgerSection id="places-add" title={t.placesAdd} description={t.placesHint}>
        <form
          className="grid gap-4 px-1 py-4 sm:grid-cols-2"
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            setTried(true);
            if (!nameOk(form.name)) return setMessage({ text: t.placeNameNeed, kind: "err" });
            setMessage(null);
            add.mutate();
          }}
        >
          <Field id="place-kind" label={t.placeKind}>
            <select id="place-kind" className={selectClass} value={form.kind} onChange={(e) => setForm((f) => ({ ...f, kind: e.target.value as PlaceKind }))}>
              {PLACE_KINDS.map((k) => (
                <option key={k} value={k}>
                  {t.placeKinds[k]}
                </option>
              ))}
            </select>
          </Field>
          <div className={cn("contents", tried && !nameOk(form.name) && "[&_#place-new-name]:border-destructive")}>
            <PlaceFields prefix="place-new" name={form.name} address={form.address} note={form.note} onChange={(patch) => setForm((f) => ({ ...f, ...patch }))} />
          </div>
          <div className="sm:col-span-2">
            <Button type="submit" disabled={add.isPending}>
              <Plus className="h-4 w-4" aria-hidden="true" />
              {t.placesAdd}
            </Button>
          </div>
        </form>
      </LedgerSection>

      {places.isLoading ? (
        <p className="px-1 py-4 text-sm text-text-muted">{uk.common.loading}</p>
      ) : places.isError ? (
        <p className="px-1 py-4 text-sm text-destructive">{(places.error as Error).message}</p>
      ) : (
        PLACE_KINDS.map((kind) => {
          const group = items.filter((p) => p.kind === kind);
          const Icon = kind === "cemetery" ? Landmark : Building2;
          return (
            <LedgerSection key={kind} id={`places-${kind}`} title={t.placeGroups[kind]} description={group.length > 0 ? `${group.filter((p) => p.active).length} / ${group.length}` : undefined}>
              {group.length === 0 ? (
                <p className="px-1 py-4 text-sm text-text-muted">{t.placesEmptyGroup}</p>
              ) : (
                <ul>
                  {group.map((p) => (
                    <li key={p.id} className={cn("flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-border px-1 py-3", !p.active && "opacity-60")}>
                      <Icon className="h-5 w-5 shrink-0 text-text-muted" aria-hidden="true" />
                      <span className="min-w-0 flex-1">
                        <span className="block break-words font-semibold text-text-main">{p.name}</span>
                        {(p.address || p.note) && <span className="block break-words text-sm text-text-muted">{[p.address, p.note].filter(Boolean).join(" · ")}</span>}
                      </span>
                      <span className={cn("text-sm font-medium", p.active ? "text-primary" : "text-text-muted")}>{p.active ? t.fleetActive : t.fleetInactive}</span>
                      <Button type="button" variant="ghost" size="sm" aria-label={`${t.placeEdit}: ${p.name}`} onClick={() => setEditing(p)}>
                        <Pencil className="h-4 w-4" aria-hidden="true" />
                        {t.placeEdit}
                      </Button>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        aria-label={`${p.active ? t.fleetDeactivate : t.fleetActivate}: ${p.name}`}
                        disabled={toggle.isPending}
                        onClick={() =>
                          p.active
                            ? ask({ title: t.fleetDeactivate, description: t.placeDeactivateConfirm(p.name), actionLabel: t.fleetDeactivate, onConfirm: () => toggle.mutate(p) })
                            : toggle.mutate(p)
                        }
                      >
                        {p.active ? t.fleetDeactivate : t.fleetActivate}
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </LedgerSection>
          );
        })
      )}

      <Dialog open={editing !== null} onOpenChange={(o) => !o && setEditing(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{editing ? t.placeEditTitle(editing.name) : ""}</DialogTitle>
          </DialogHeader>
          {editing && (
            <EditPlaceForm
              place={editing}
              onDone={() => {
                setEditing(null);
                setMessage({ text: t.placeUpdated, kind: "ok" });
                void refresh();
              }}
            />
          )}
        </DialogContent>
      </Dialog>
      {dialog}
    </div>
  );
}
