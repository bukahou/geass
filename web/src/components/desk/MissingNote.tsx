"use client";

/**
 * 这一块缺了什么的一句话 + 重试: 「电影没取到 [重试]」「有 2 部没取到 [重试]」。
 *
 * ⭐ 放在缺了东西的那一块里, 已经取到的照常显示; 重试只重取那一块, 期间内容不动 (⛔ 不退回骨架)。
 * ⭐ 都取到时什么都不画。
 */
import { useState } from "react";
import { useTranslations } from "next-intl";
import type { MissingPart } from "@/api/v2/generated/model";
import { toast } from "@/store/toastStore";
import { Button } from "./Button";
import { cn } from "./cn";
import { missingPhrases } from "./missing";
import { useMediaTypeLabel } from "./useMediaTypeLabel";
import s from "./State.module.css";

/** 重取的结果: null = 又失败了; 还带着 missing = 仍然缺 */
export type Refilled = { missing?: MissingPart[] } | null | undefined;

export function MissingNote({ parts, onRetry, className }: { parts?: MissingPart[]; onRetry: () => Promise<Refilled>; className?: string }) {
  const t = useTranslations("state");
  const typeLabel = useMediaTypeLabel();
  const [busy, setBusy] = useState(false);
  if (!parts?.length) return null;
  const retry = async () => {
    setBusy(true);
    const got = await onRetry();
    setBusy(false);
    if (!got || got.missing?.length) toast(t("missing.still"));
  };
  return (
    <div className={cn(s.missing, className)} role="status">
      <span>{missingPhrases(parts, typeLabel, (key, values) => t(`missing.${key}`, values)).join(" · ")}</span>
      <Button size="sm" onClick={retry} disabled={busy} aria-busy={busy}>
        {t("retry")}
      </Button>
    </div>
  );
}
