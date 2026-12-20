import { expect, it } from "vitest";
import { readUiScale, storeUiScale } from "./uiScale";

it("isolates personal scales and keeps an explicit reset distinct from the login default", () => {
  storeUiScale(1.25);
  expect(readUiScale(4)).toBe(1.25);
  storeUiScale(0.9, 4);
  storeUiScale(1, 5);
  expect([readUiScale(), readUiScale(4), readUiScale(5)]).toEqual([1.25, 0.9, 1]);
  localStorage.clear();
});
