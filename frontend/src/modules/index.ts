/**
 * Installed frontend modules. To add one, create `src/modules/<name>/module.tsx` exporting an
 * `AppModule` (see `src/platform/modules.ts`; `modules/transport` is a minimal template) and list it here.
 * The order desk is part of the dev build only (`DEV` in platform/dev, false on main).
 */

import type { AppModule } from "@/platform/modules";
import { DEV } from "@/platform/dev/dev";
import { reportsModule } from "@/modules/reports/module";
import { transportModule } from "@/modules/transport/module";
import { managementModule } from "@/modules/management/module";
import { ordersModule } from "@/modules/orders/module";

export const installedModules: AppModule[] = [reportsModule, ...(DEV ? [ordersModule] : []), transportModule, managementModule];
