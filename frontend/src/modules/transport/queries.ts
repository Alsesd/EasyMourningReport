/** Query options shared by several transport screens: one key per endpoint and arguments. */

import { queryOptions } from "@tanstack/react-query";
import { transportApi } from "./api";

/** The fleet: the cars in work, or with `all` the ones taken out too. Invalidate both with ["transport", "cars"]. */
export const carsQuery = (all = false) => queryOptions({ queryKey: ["transport", "cars", all ? "all" : "active"], queryFn: () => transportApi.cars(all) });
