"use client";

/** 「没收到？看看垃圾邮件，或 58 秒后重新发。」—— 等够了, 「重新发」才变成能按的 */
import { useTranslations } from "next-intl";
import { TextLink } from "@/components/desk/form";
import { gateStyles as s } from "./GateWall";

/** 超过这么久就说分钟: 每秒跳一次的大数字没人看 */
const COUNT_SECONDS_UP_TO = 90;

export function ResendHint({ left, onResend }: { left: number; onResend: () => void }) {
  const t = useTranslations("auth.resend");
  return (
    <span className={s.resend}>
      {left > COUNT_SECONDS_UP_TO
        ? t("minutes", { minutes: Math.ceil(left / 60) })
        : left > 0
          ? t("seconds", { seconds: left })
          : t.rich("ready", { again: (words) => <TextLink onClick={onResend}>{words}</TextLink> })}
    </span>
  );
}
