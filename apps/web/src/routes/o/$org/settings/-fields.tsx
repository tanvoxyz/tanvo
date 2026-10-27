// Controls of the settings forms: a logo picker.
import { Avatar } from "@tanvo/ui/avatar";
import { Button } from "@tanvo/ui/button";
import { useT } from "@tanvo/ui/i18n";
import { useEffect, useRef, useState } from "react";

const MAX_LOGO = 800 * 1024;

/** A logo: the current image, a button choosing a new one (PNG, JPEG or SVG, at most 800 KB). */
export function LogoPicker({
  name,
  src,
  file,
  onChange,
  disabled,
  svg,
}: {
  name: string;
  src?: string;
  file: File | null;
  onChange: (file: File | null) => void;
  disabled?: boolean;
  /** Accepts SVG images too. */
  svg?: boolean;
}) {
  const t = useT();
  const input = useRef<HTMLInputElement>(null);
  const [preview, setPreview] = useState<string>();
  const [error, setError] = useState(false);
  useEffect(() => {
    if (!file) return setPreview(undefined);
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);
  return (
    <div className="flex items-center gap-4">
      <Avatar name={name || "?"} src={preview ?? (src || undefined)} size={56} square />
      <div className="flex flex-col gap-1.5">
        <div className="flex gap-2">
          <Button size="sm" icon="upload" disabled={disabled} onClick={() => input.current?.click()}>
            {t("settings.uploadLogo")}
          </Button>
          {file && (
            <Button size="sm" variant="ghost" onClick={() => onChange(null)}>
              {t("common.cancel")}
            </Button>
          )}
        </div>
        <span className={error ? "text-caption text-danger-fg" : "text-caption text-fg-muted"}>
          {error ? t("settings.logoTooLarge") : t(svg ? "settings.logoHintSvg" : "settings.logoHint")}
        </span>
      </div>
      <input
        ref={input}
        type="file"
        hidden
        accept={svg ? "image/png,image/jpeg,image/svg+xml" : "image/png,image/jpeg"}
        onChange={(e) => {
          const f = e.target.files?.[0];
          e.target.value = "";
          if (!f) return;
          setError(f.size > MAX_LOGO);
          if (f.size <= MAX_LOGO) onChange(f);
        }}
      />
    </div>
  );
}
