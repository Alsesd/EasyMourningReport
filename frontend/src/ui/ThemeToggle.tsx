import { useTheme, type Theme } from "@/platform/theme/ThemeContext";
import { ukPlatform as uk } from "@/platform/i18n";
import { Sun, Moon, Laptop, Minus, Plus } from "lucide-react";
import { DEFAULT_UI_SCALE, UI_SCALES, stepUiScale } from "@/platform/theme/uiScale";
import { useState, useRef, useEffect, useId, type KeyboardEvent } from "react";
import { cn } from "@/ui/utils";

/** The menu's enabled items in order. */
function menuItems(menu: HTMLElement | null): HTMLElement[] {
  return Array.from(menu?.querySelectorAll<HTMLElement>('[role^="menuitem"]:not([disabled])') ?? []);
}

/**
 * «Вигляд»: theme (light, dark, system) and the interface scale, as a menu with the menu keyboard model: focus moves
 * into it on open (to the chosen theme), ↑/↓/Home/End move between the items, Escape (or Tab) closes it and focus
 * returns to the trigger. The themes are radio items, so the chosen one is announced.
 */
export function ThemeToggle({ className, placement = "down", showLabel = placement === "up" }: { className?: string; /** "up" at the bottom of the screen (sidebar footer). */ placement?: "down" | "up"; /** Show the current theme name next to the icon (default: in the sidebar only). */ showLabel?: boolean }) {
  const { theme, effectiveTheme, setTheme, scale, setScale } = useTheme();
  const [isOpen, setIsOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const menuId = useId();
  /** Where focus goes when the menu opens: the chosen theme, or the first/last item (↓/↑ on the trigger). */
  const openFocus = useRef<"selected" | "first" | "last">("selected");

  const items = () => menuItems(menuRef.current);
  const close = (focusTrigger = true) => {
    setIsOpen(false);
    if (focusTrigger) triggerRef.current?.focus();
  };

  useEffect(() => {
    if (!isOpen) return;
    const list = menuItems(menuRef.current);
    const target =
      openFocus.current === "first" ? list[0] : openFocus.current === "last" ? list[list.length - 1] : (list.find((el) => el.getAttribute("aria-checked") === "true") ?? list[0]);
    target?.focus();
  }, [isOpen]);

  const onMenuKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const list = items();
    const at = list.indexOf(document.activeElement as HTMLElement);
    let next: number | null = null;
    switch (e.key) {
      case "ArrowDown":
        next = at < 0 ? 0 : (at + 1) % list.length;
        break;
      case "ArrowUp":
        next = at < 0 ? list.length - 1 : (at - 1 + list.length) % list.length;
        break;
      case "Home":
        next = 0;
        break;
      case "End":
        next = list.length - 1;
        break;
      case "Escape":
        e.preventDefault();
        close();
        return;
      case "Tab":
        close(false);
        return;
      default:
        return;
    }
    e.preventDefault();
    list[next]?.focus();
  };

  const onTriggerKey = (e: KeyboardEvent<HTMLButtonElement>) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      openFocus.current = e.key === "ArrowDown" ? "first" : "last";
      setIsOpen(true);
    }
  };

  useEffect(() => {
    function handleClickOutside(event: MouseEvent) {
      if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
        setIsOpen(false);
      }
    }
    if (isOpen) {
      document.addEventListener("mousedown", handleClickOutside);
    }
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, [isOpen]);

  const options: { value: Theme; label: string; icon: typeof Sun }[] = [
    { value: "light", label: uk.nav.themeLight, icon: Sun },
    { value: "dark", label: uk.nav.themeDark, icon: Moon },
    { value: "system", label: uk.nav.themeSystem, icon: Laptop },
  ];

  const currentLabel = theme === "light" ? uk.nav.themeLight : theme === "dark" ? uk.nav.themeDark : uk.nav.themeSystem;

  return (
    <div className={cn("relative inline-block text-left", className)} ref={containerRef}>
      <button
        ref={triggerRef}
        type="button"
        id="theme-toggle"
        onClick={() => {
          openFocus.current = "selected";
          setIsOpen((prev) => !prev);
        }}
        onKeyDown={onTriggerKey}
        title={`${uk.nav.appearance}: ${currentLabel}`}
        className={cn(
          "inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-control text-sm font-medium text-text-muted transition-colors hover:bg-surface-raised hover:text-text-main focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary",
          showLabel ? "gap-2 px-3" : "px-2.5",
          isOpen && "bg-surface-raised text-text-main",
        )}
        aria-label={showLabel ? undefined : `${uk.nav.appearance}: ${currentLabel}`}
        aria-expanded={isOpen}
        aria-haspopup="menu"
        aria-controls={isOpen ? menuId : undefined}
      >
        {effectiveTheme === "dark" ? (
          <Moon className="h-5 w-5" strokeWidth={1.8} aria-hidden="true" />
        ) : (
          <Sun className="h-5 w-5" strokeWidth={1.8} aria-hidden="true" />
        )}
        {showLabel && <span>{currentLabel}</span>}
      </button>

      {isOpen && (
        <div
          ref={menuRef}
          id={menuId}
          role="menu"
          onKeyDown={onMenuKey}
          aria-orientation="vertical"
          aria-labelledby="theme-toggle"
          className={cn("z-50 max-h-[calc(100dvh-6rem)] overflow-y-auto", placement === "up" ? "absolute bottom-full left-0 mb-1.5 w-60 origin-bottom-left" : "fixed inset-x-4 top-16 sm:absolute sm:inset-x-auto sm:right-0 sm:top-full sm:mt-1.5 sm:w-60 sm:origin-top-right", "rounded-control border border-border bg-surface py-1 shadow-overlay focus:outline-none")}
        >
          {options.map((opt) => {
            const Icon = opt.icon;
            const isSelected = theme === opt.value;
            return (
              <button
                key={opt.value}
                type="button"
                role="menuitemradio"
                aria-checked={isSelected}
                tabIndex={-1}
                onClick={() => {
                  setTheme(opt.value);
                  close();
                }}
                className={cn(
                  "w-full flex items-center px-3 py-2 text-sm text-left min-h-[44px] hover:bg-surface-raised focus-visible:bg-surface-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary transition-colors",
                  isSelected ? "font-semibold text-primary" : "text-text-main"
                )}
              >
                <Icon className="h-4 w-4 mr-2 opacity-70" aria-hidden="true" />
                {opt.label}
              </button>
            );
          })}
          <div className="mt-1 border-t border-border px-3 pb-1.5 pt-2" role="group" aria-label={uk.nav.uiScale}>
            <p className="text-xs text-text-muted">{uk.nav.uiScale}</p>
            <div className="mt-1 flex items-center gap-1">
              <button
                type="button"
                role="menuitem"
                tabIndex={-1}
                onClick={() => setScale(stepUiScale(scale, -1))}
                disabled={scale === UI_SCALES[0]}
                aria-label={uk.nav.uiScaleSmaller}
                className="inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-control border border-border hover:bg-surface-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-40"
              >
                <Minus className="h-4 w-4" aria-hidden="true" />
              </button>
              <button
                type="button"
                role="menuitem"
                tabIndex={-1}
                onClick={() => setScale(DEFAULT_UI_SCALE)}
                aria-label={uk.nav.uiScaleReset}
                title={uk.nav.uiScaleReset}
                className="figure min-h-[44px] flex-1 rounded-control text-sm font-semibold text-text-main hover:bg-surface-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary"
              >
                <span aria-live="polite">{Math.round(scale * 100)}%</span>
              </button>
              <button
                type="button"
                role="menuitem"
                tabIndex={-1}
                onClick={() => setScale(stepUiScale(scale, 1))}
                disabled={scale === UI_SCALES[UI_SCALES.length - 1]}
                aria-label={uk.nav.uiScaleLarger}
                className="inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-control border border-border hover:bg-surface-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:opacity-40"
              >
                <Plus className="h-4 w-4" aria-hidden="true" />
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
