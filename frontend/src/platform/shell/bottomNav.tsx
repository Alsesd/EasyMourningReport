/**
 * A page that brings its own bottom bar (a step flow's «Назад / Далі») asks the shell to hide the app's bottom
 * navigation while it is shown, so the two bars never stack. AdminLayout provides the setter; without a provider
 * (tests, other shells) the hook does nothing.
 */

import { createContext, useContext, useEffect } from "react";

export const BottomNavControl = createContext<(hidden: boolean) => void>(() => undefined);

export function useHideBottomNav(hidden: boolean) {
  const setHidden = useContext(BottomNavControl);
  useEffect(() => {
    if (!hidden) return;
    setHidden(true);
    return () => setHidden(false);
  }, [hidden, setHidden]);
}
