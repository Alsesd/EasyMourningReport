/** An address the app does not know: say so, instead of quietly showing another page. */

import { useEffect } from "react";
import { Link } from "react-router-dom";
import { ukPlatform as uk } from "@/platform/i18n";
import { buttonClass } from "@/ui/Button";

export function NotFoundPage() {
  useEffect(() => {
    document.title = `${uk.notFound.title} — ${uk.appTitle}`;
  }, []);
  return (
    <div className="mx-auto flex max-w-md flex-col items-start gap-3 px-4 py-16">
      <h1 className="text-2xl">{uk.notFound.title}</h1>
      <p className="text-text-muted">{uk.notFound.text}</p>
      <Link to="/" className={buttonClass("primary")}>
        {uk.notFound.home}
      </Link>
    </div>
  );
}
