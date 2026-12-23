/**
 * Small notices above the bottom navigation: a new version is ready, or a tapped notification waits because opening
 * it would take the person away from something unfinished. Neither acts without a tap.
 */

import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { X } from "lucide-react";
import { personIsBusy } from "@/platform/device/interruption";
import { applyUpdate, clearTarget, useWorkerState } from "@/platform/device/worker";
import { ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";

const t = uk.device;

function Bar({ text, action, onAction, onClose }: { text: string; action: string; onAction: () => void; onClose: () => void }) {
  return (
    <div
      role="status"
      className="fixed inset-x-3 bottom-[calc(var(--bottom-nav-height)+0.75rem)] z-30 mx-auto flex max-w-md items-center gap-2 rounded-control border border-border bg-surface py-1 pl-4 pr-1 text-sm text-text-main shadow-lg print:hidden lg:bottom-4 lg:left-auto lg:right-4 lg:mx-0"
    >
      <span className="min-w-0 flex-1">{text}</span>
      <Button type="button" variant="primary" size="sm" className="min-h-touch" onClick={onAction}>
        {action}
      </Button>
      <button
        type="button"
        aria-label={uk.common.close}
        onClick={onClose}
        className="grid h-11 w-11 shrink-0 place-items-center rounded-control text-text-muted hover:text-text-main focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-primary"
      >
        <X className="h-4 w-4" aria-hidden="true" />
      </button>
    </div>
  );
}

export function AppNotices() {
  const { target, outdated } = useWorkerState();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const [held, setHeld] = useState<string | null>(null);
  const [hidden, setHidden] = useState(false);

  useEffect(() => {
    if (!target) return;
    clearTarget();
    if (target === window.location.pathname + window.location.search) return;
    if (personIsBusy()) setHeld(target);
    else {
      setHeld(null);
      navigate(target);
    }
  }, [target, navigate]);

  if (pathname.startsWith("/print/")) return null;
  if (held)
    return (
      <Bar
        text={t.openHeld}
        action={t.openHeldAction}
        onAction={() => {
          setHeld(null);
          navigate(held);
        }}
        onClose={() => setHeld(null)}
      />
    );
  if (outdated && !hidden) return <Bar text={t.newVersion} action={t.update} onAction={() => applyUpdate()} onClose={() => setHidden(true)} />;
  return null;
}
