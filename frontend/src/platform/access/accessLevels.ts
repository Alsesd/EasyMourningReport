/**
 * Access levels: a readable view of a role's plain permission codes. Nothing here is stored. A role is read into
 * levels to show it, and choosing a level writes that area's codes back into the plain list.
 */

import type { AccessAreaDTO, AccessLevelDTO, PermissionDTO } from "@/platform/api/types";

export type AreaMatch =
  | { kind: "none" }
  | { kind: "level"; level: AccessLevelDTO }
  /** The role holds some of the area's codes, but no level describes them. */
  | { kind: "special"; codes: string[] };

/** Every code the area is about. */
export function areaCodes(area: AccessAreaDTO): Set<string> {
  return new Set(area.levels.flatMap((l) => [...l.codes, ...l.covers]));
}

/** A level matches when the role holds all its codes and any other code of the area is one the level covers. */
export function matchArea(area: AccessAreaDTO, selected: readonly string[]): AreaMatch {
  const own = areaCodes(area);
  const held = selected.filter((c) => own.has(c));
  if (held.length === 0) return { kind: "none" };
  const level = area.levels.find(
    (l) => l.codes.every((c) => held.includes(c)) && held.every((c) => l.codes.includes(c) || l.covers.includes(c)),
  );
  return level ? { kind: "level", level } : { kind: "special", codes: held };
}

/**
 * The code list after choosing a level (null: no access): only this area's codes are replaced. Choosing what the role
 * already has returns the list as it is. Codes the new level covers stay when the role holds them: who may assign a role
 * is decided by its exact codes, so raising a level must not quietly take a code away.
 */
export function applyLevel(area: AccessAreaDTO, selected: string[], levelKey: string | null): string[] {
  const now = matchArea(area, selected);
  if (now.kind === "level" ? now.level.key === levelKey : now.kind === "none" && levelKey === null) return selected;
  const own = areaCodes(area);
  const level = area.levels.find((l) => l.key === levelKey);
  const codes = level?.codes ?? [];
  return [...selected.filter((c) => !own.has(c) || (level?.covers.includes(c) && !codes.includes(c))), ...codes];
}

/** Permissions no area includes: exceptions the editor always lists on their own. */
export function permissionsOutsideAreas(areas: AccessAreaDTO[], permissions: PermissionDTO[]): PermissionDTO[] {
  const inAreas = new Set(areas.flatMap((a) => [...areaCodes(a)]));
  return permissions.filter((p) => !inAreas.has(p.code));
}
