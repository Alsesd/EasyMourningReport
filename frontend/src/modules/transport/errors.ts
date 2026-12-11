/** Server errors in the words of the dispatcher and the desks. */

import { ApiError, statusMessage } from "@/platform/api/client";
import { uk } from "./i18n";

const t = uk.transport;

/** The machine code of a refusal (`{"detail": "...", "code": "car_required"}`), if the server sent one. */
export function errorCode(err: unknown): string | undefined {
  if (err instanceof ApiError && err.data && typeof err.data === "object" && "code" in err.data) {
    const code = (err.data as { code?: unknown }).code;
    return typeof code === "string" ? code : undefined;
  }
  return undefined;
}

/** `car_required` has its own sentence; a busy car or hall (409) carries the server's Ukrainian detail (it names the busy block), with a fallback if it is empty. */
export function transportError(err: unknown): string {
  if (errorCode(err) === "car_required") return t.carRequired;
  // A 409 without a detail of its own carries only the client's generic status text.
  if (err instanceof ApiError && err.status === 409 && err.message === statusMessage(409)) return t.carBusyFallback;
  return err instanceof Error ? err.message : uk.common.error;
}
