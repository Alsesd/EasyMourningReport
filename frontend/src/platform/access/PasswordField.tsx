/** A password an administrator sets for someone else: it can be shown and generated, since it has to be passed on. */

import { useState } from "react";
import { Dices, Eye, EyeOff } from "lucide-react";
import { generatePassword } from "@/platform/access/NewOrganisationForm";
import { ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";
import { Input } from "@/ui/Input";

export function PasswordField({
  id,
  label,
  rule,
  value,
  onChange,
  minLength,
  required,
}: {
  id: string;
  label: string;
  rule: string;
  value: string;
  onChange: (value: string) => void;
  minLength?: number;
  required?: boolean;
}) {
  const [show, setShow] = useState(false);
  const toggle = show ? uk.auth.hidePassword : uk.auth.showPassword;
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-xs font-medium text-text-muted">{label}</label>
      <div className="flex gap-1.5">
        <Input
          id={id}
          type={show ? "text" : "password"}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          minLength={minLength}
          required={required}
          autoComplete="new-password"
          autoCapitalize="none"
          spellCheck={false}
          aria-describedby={`${id}-rule`}
          className="h-11 min-w-0 flex-1"
        />
        <Button type="button" variant="outline" size="icon" className="min-h-[44px] min-w-[44px]" aria-label={toggle} title={toggle} aria-pressed={show} onClick={() => setShow(!show)}>
          {show ? <EyeOff className="h-4 w-4" aria-hidden="true" /> : <Eye className="h-4 w-4" aria-hidden="true" />}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="icon"
          className="min-h-[44px] min-w-[44px]"
          aria-label={uk.access.generatePassword}
          title={uk.access.generatePassword}
          onClick={() => {
            onChange(generatePassword());
            setShow(true);
          }}
        >
          <Dices className="h-4 w-4" aria-hidden="true" />
        </Button>
      </div>
      <p id={`${id}-rule`} className="text-xs text-text-muted">{rule}</p>
    </div>
  );
}
