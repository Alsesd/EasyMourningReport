import { createContext, useContext, useMemo, useSyncExternalStore, type ReactNode } from "react";
import { todayIso } from "./i18n";

const BusinessDay = createContext<string | null>(null);

function subscribe(refresh: () => void) {
  const timer = window.setInterval(refresh, 60_000);
  document.addEventListener("visibilitychange", refresh);
  return () => {
    window.clearInterval(timer);
    document.removeEventListener("visibilitychange", refresh);
  };
}

// Read synchronously on sign-in, so even forms that initialise a date only once use the business calendar.
export function BusinessDayProvider({ timeZone, children }: { timeZone?: string; children: ReactNode }) {
  const readDay = useMemo(() => {
    if (!timeZone) return todayIso;
    try {
      // Swedish uses the same YYYY-MM-DD calendar format as the API.
      const format = new Intl.DateTimeFormat("sv-SE", { timeZone });
      return () => format.format(new Date());
    } catch {
      // Older devices may not know a newly named IANA zone.
      return todayIso;
    }
  }, [timeZone]);
  const day = useSyncExternalStore(subscribe, readDay);
  return <BusinessDay.Provider value={day}>{children}</BusinessDay.Provider>;
}

export function useToday(): string {
  return useContext(BusinessDay) ?? todayIso();
}
