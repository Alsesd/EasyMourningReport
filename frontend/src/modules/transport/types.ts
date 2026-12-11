/** Transport v2 shapes, aliased from the hand-maintained schema (platform/api/types.ts belongs to the shell). */

import type { components } from "@/platform/api/schema";

type S = components["schemas"];

export type Car = S["TransportCarDTO"];
export type CarInput = S["TransportCarInputDTO"];
export type CargoLine = S["CargoLineDTO"];
export type ManifestEntry = S["ManifestEntryDTO"];
export type Manifest = S["ManifestDTO"];
export type CatalogItem = S["CatalogItemDTO"];
export type ProductRequest = S["ProductRequestDTO"];
export type ProductRequestItem = S["ProductRequestItemDTO"];
export type ProductRequestInput = S["ProductRequestInputDTO"];
export type RequestCarrier = S["RequestCarrierDTO"];
export type Run = S["TransportRunDTO"];
export type RunStop = S["RunStopDTO"];
export type RunInput = S["TransportRunInputDTO"];
export type Assignment = S["TransportAssignmentDTO"];
export type Board = S["TransportBoardDTO"];
export type Place = S["TransportPlaceDTO"];
export type PlaceKind = Place["kind"];
export type PlaceInput = S["TransportPlaceInputDTO"];
export type PlacePatch = S["TransportPlacePatchDTO"];
export type Ritual = S["TransportRitualDTO"];
export type Final = S["TransportFinalDTO"];
export type CarBooking = S["TransportCarBookingDTO"];
export type CarriersInput = S["TransportCarriersInputDTO"];
export type Schedule = S["TransportScheduleDTO"];
export type ScheduleResource = S["TransportScheduleResourceDTO"];
export type ScheduleBooking = S["TransportScheduleBookingDTO"];
export type OverrideInput = S["TransportOverrideInputDTO"];
export type OverrideResult = S["TransportOverrideResultDTO"];

export type RequestStatus = ProductRequest["status"];
export type RunStatus = Run["status"];
