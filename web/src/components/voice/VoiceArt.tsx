/**
 * 音声主视觉 —— 音声没有封面, 用「作品名 + 系列 + 声波」拼一张。
 *
 * ⭐ 颜色按 id 生成 (色相 = id × 47 mod 360): 同一部作品在作品页 / 播放条 / 全屏页恒定同色,
 *   相邻 id 的色相差得开, 列表里不会一片同色。
 * ⭐ 声波高度也由 id 决定 (确定性), ⛔ 不用随机数 —— 服务端渲染与浏览器渲染必须一致。
 * big: 作品页 / 全屏页的大图, 叠作品名 (给了 title 时); 小图 (播放条) 只有声波。bars: 声波有几根 (私密区的系列卡要细密一些)。
 */
import { useTranslations } from "next-intl";
import { cn } from "@/components/desk/cn";
import s from "./VoiceArt.module.css";

export const voiceHue = (id: number) => (id * 47) % 360;

export function VoiceArt({ id, title, series, big, bars: count, className }: { id: number; title?: string; series?: string; big?: boolean; bars?: number; className?: string }) {
  const t = useTranslations("voice");
  const bars = Array.from({ length: count ?? (big ? 36 : 9) }, (_, i) => 18 + Math.round(Math.abs(Math.sin(i * 1.7 + id) * 62) + (i % 5) * 4));
  return (
    <div className={cn(s.art, big && s.big, className)} style={{ "--h": voiceHue(id) } as React.CSSProperties} aria-hidden={!big}>
      <div className={s.wave}>
        {bars.map((v, i) => (
          <i key={i} style={{ height: `${v}%` }} />
        ))}
      </div>
      {big && title && (
        <div className={s.text}>
          <span>{series ? `${t("label")} · ${series}` : t("label")}</span>
          <b>{title}</b>
        </div>
      )}
    </div>
  );
}
