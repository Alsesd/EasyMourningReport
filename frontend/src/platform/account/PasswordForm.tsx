/** Change your own password; shown in the account menu's dialog. */

import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { accessApi } from "@/platform/access/api";
import { syncPushSubscription } from "@/platform/device/push";
import { ukPlatform as uk } from "@/platform/i18n";
import { Button } from "@/ui/Button";
import { Input } from "@/ui/Input";
import { Notice, type NoticeMessage } from "@/ui/Notice";
import {
  MIN_PASSWORD_LENGTH,
  PASSWORD_RULE,
  isAcceptablePassword,
} from "@/platform/passwordPolicy";

export function PasswordForm({ onDone }: { onDone?: () => void }) {
  const [current, setCurrent] = useState("");
  const [password, setPassword] = useState("");
  const [message, setMessage] = useState<NoticeMessage | null>(null);
  const change = useMutation({
    mutationFn: ({
      current,
      password,
    }: {
      current: string;
      password: string;
    }) => accessApi.changeOwnPassword(current, password),
    onSuccess: (res) => {
      setCurrent("");
      setPassword("");
      // A password change signs out the other sessions and drops push subscriptions; keep this browser subscribed.
      void syncPushSubscription().catch(() => undefined);
      setMessage({ text: res?.message || uk.account.changed, kind: "ok" });
      onDone?.();
    },
    onError: (err: Error) =>
      setMessage({
        text: err.message || "Не вдалося змінити пароль.",
        kind: "err",
      }),
  });

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        if (current && isAcceptablePassword(password))
          change.mutate({ current, password });
      }}
      className="space-y-4"
    >
      <p className="text-sm text-text-muted">{uk.account.description}</p>
      <Notice
        message={message}
        onDismiss={() => setMessage(null)}
        dismissLabel={uk.common.close}
      />
      <div className="space-y-1.5">
        <label
          htmlFor="own-current-password"
          className="block text-xs font-medium text-text-muted"
        >
          {uk.account.currentPassword}
        </label>
        <Input
          id="own-current-password"
          type="password"
          autoComplete="current-password"
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
          placeholder={uk.account.currentPasswordPlaceholder}
          required
          className="h-11"
        />
      </div>
      <div className="space-y-1.5">
        <label
          htmlFor="own-password"
          className="block text-xs font-medium text-text-muted"
        >
          {uk.account.newPassword}
        </label>
        <Input
          id="own-password"
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          placeholder={uk.account.placeholder}
          minLength={MIN_PASSWORD_LENGTH}
          required
          className="h-11"
        />
        <span className="text-xs text-text-muted">{PASSWORD_RULE}</span>
      </div>
      <Button
        type="submit"
        className="min-h-[44px]"
        disabled={
          !current || !isAcceptablePassword(password) || change.isPending
        }
      >
        {change.isPending ? uk.common.loading : uk.account.changeButton}
      </Button>
    </form>
  );
}
