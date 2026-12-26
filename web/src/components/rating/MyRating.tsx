"use client";

/**
 * 「我的评分」: 一排星, 点哪颗就是几星, 马上生效; 想改点别的星, 不想要了点「清除」。
 *
 * ⭐ 有几颗星、哪几颗带说明 (「以后不再推荐这一集」, 见 ratingNote) 都由后端给的档位定; 后端说不能打分、没给档位时整个不显示。
 * ⭐ 星是一组单选按钮: 键盘与读屏照浏览器自带的规矩走 (方向键换、Tab 整组进出)。
 * ⭐ 作品页与全屏播放是同一份 (见 ratings.ts); 只画当前这一部, 换一集就换成那一集的。
 */
import { useId, useRef, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { Star } from "lucide-react";
import { useTranslations } from "next-intl";
import type { MediaType } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { loginHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { toast } from "@/store/toastStore";
import { ratingNote } from "./ratingNote";
import { ratings } from "./ratings";
import s from "./MyRating.module.css";

/** 触屏没有「悬停」: 点一下会留在那颗星上, 看着像多打了一颗 */
const canHover = () => window.matchMedia("(hover: hover)").matches;

/** @param beside 放在播放键旁边 (全屏播放): 不写「我的评分」四个字, 说明换到星的下面靠右 */
export function MyRating({ mediaType, mediaId, beside, className }: { mediaType: MediaType; mediaId: number; beside?: boolean; className?: string }) {
  const t = useTranslations("rating");
  const name = useId();
  const group = useRef<HTMLDivElement>(null);
  const router = useRouter();
  const pathname = usePathname();
  const authed = useAuthStore((st) => st.isAuthenticated);
  const rating = ratings.useRating(mediaType, mediaId);
  const [hover, setHover] = useState(0);
  if (!rating) return null;

  const { levels, stars, voiceType } = rating;
  const shown = hover || stars;
  const note = ratingNote(
    t,
    levels.find((l) => l.stars === shown),
    voiceType,
  );

  function rate(n: number) {
    if (!authed) return router.push(loginHref(pathname));
    setHover(0); // 点完就不是预览了
    ratings.rate(mediaType, mediaId, n, (outcome) =>
      toast("failed" in outcome ? t("failed") : outcome.saved ? t("saved", { n: outcome.saved }) : t("cleared")),
    );
  }

  return (
    <div className={cn(s.rating, beside && s.beside, className)}>
      {!beside && <span className={s.label}>{t("mine")}</span>}
      <div ref={group} role="radiogroup" aria-label={t("mine")} className={cn(s.stars, hover > 0 && s.preview)} onMouseLeave={() => setHover(0)}>
        {levels.map((l) => (
          <label key={l.stars} className={cn(s.star, l.stars <= shown && s.on)} onMouseEnter={() => canHover() && setHover(l.stars)}>
            <input type="radio" name={name} checked={l.stars === stars} onChange={() => rate(l.stars)} aria-label={t("stars", { n: l.stars })} />
            <Star aria-hidden />
          </label>
        ))}
      </div>
      <div className={s.say}>
        <span aria-live="polite">
          {shown ? <b>{t("stars", { n: shown })}</b> : t("none")}
          {note && ` · ${note}`}
        </span>
        {stars > 0 && !hover && (
          <button
            type="button"
            className={s.clear}
            onClick={() => {
              rate(0);
              // 这个按钮马上就没了, 焦点交回星上
              group.current?.querySelector("input")?.focus();
            }}
          >
            {t("clear")}
          </button>
        )}
      </div>
    </div>
  );
}
