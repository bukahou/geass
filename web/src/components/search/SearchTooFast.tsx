/**
 * 「搜得太快了，过几秒再试」—— 后端拦下 (429) 时显示, 与「没有结果」「没取到」都分开。
 *
 * ⭐ 已经显示着的结果留着: 有的话说明下面是哪个词的 (那时输入框里已经是新词了)。
 * ⛔ 不自动重试: 由用户点, 或者接着改关键词。
 */
import { useTranslations } from "next-intl";
import { SectionFailure } from "@/components/desk";

export function SearchTooFast({ onRetry, keptQ }: { onRetry: () => void; keptQ?: string }) {
  const t = useTranslations("search");
  return <SectionFailure onRetry={onRetry} title={t("tooFast")} hint={keptQ ? t("tooFastKept", { q: keptQ }) : t("tooFastHint")} />;
}
