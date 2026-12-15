/** Small form pieces shared by the transport forms. */

import { uk } from "@/modules/transport/i18n";
import { Switch } from "@/ui/Switch";

/** A labelled control, with an optional hint under it (`${id}-hint`). */
export function Field({ id, label, hint, className, children }: { id: string; label: string; hint?: React.ReactNode; className?: string; children: React.ReactNode }) {
  return (
    <div className={className}>
      <label htmlFor={id} className="mb-1.5 block text-sm font-medium text-text-main">
        {label}
      </label>
      {children}
      {hint && (
        <p id={`${id}-hint`} className="mt-1 text-xs text-text-muted">
          {hint}
        </p>
      )}
    </div>
  );
}

/** «Увімкнено / Вимкнено» texts of the module's on/off switches. */
export const onOff = { onText: uk.system.on, offText: uk.system.off };

/** An on/off setting on its own row: the label on the left, the switch on the right. */
export function SwitchRow({ label, checked, onChange }: { label: string; checked: boolean; onChange: (on: boolean) => void }) {
  return (
    <div className="flex min-h-[44px] items-center justify-between gap-3">
      <span className="text-sm font-medium text-text-main">{label}</span>
      <Switch label={label} {...onOff} checked={checked} onChange={onChange} />
    </div>
  );
}
