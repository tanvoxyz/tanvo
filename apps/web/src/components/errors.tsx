// The pages of errors: not found, forbidden and unexpected.
import { Code } from "@connectrpc/connect";
import { Link } from "@tanstack/react-router";
import { Button, buttonClass } from "@tanvo/ui/button";
import { EmptyState } from "@tanvo/ui/empty";
import { useT } from "@tanvo/ui/i18n";
import { errorMessage, isCode } from "~/lib/query.ts";

/** The page of an unknown address. */
export function NotFound() {
  const t = useT();
  return (
    <EmptyState
      icon="search"
      title={t("common.notFound")}
      description={t("common.notFoundHint")}
      actions={
        <Link to="/" className={buttonClass("secondary")}>
          {t("common.goHome")}
        </Link>
      }
    />
  );
}

/** The page of an error a route threw. */
export function ErrorPage({ error, reset }: { error: unknown; reset?: () => void }) {
  const t = useT();
  if (isCode(error, Code.NotFound)) return <NotFound />;
  if (isCode(error, Code.PermissionDenied)) {
    return (
      <EmptyState
        icon="lock"
        title={t("common.forbidden")}
        description={t("common.forbiddenHint")}
        actions={
          <Link to="/" className={buttonClass("secondary")}>
            {t("common.goHome")}
          </Link>
        }
      />
    );
  }
  return (
    <EmptyState
      icon="warning"
      title={t("common.errorTitle")}
      description={
        <>
          {t("common.errorHint")}
          <span className="mt-2 block font-mono text-caption text-fg-subtle">{errorMessage(error)}</span>
        </>
      }
      actions={
        reset && (
          <Button variant="secondary" icon="refresh" onClick={reset}>
            {t("common.retry")}
          </Button>
        )
      }
    />
  );
}
