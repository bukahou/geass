"use client";

/**
 * 作品页的操作: 播放 / 继续看 · 收藏 · 在追。
 *
 * ⭐ 收藏与在追是【乐观更新】: 点下去立刻变, 失败再改回来并提示。
 *   等服务端返回再变的话, 按钮会有半秒"没反应", 用户会再点一次 —— 于是又切回去了。
 * ⭐ 「在追」与「收藏」是两件事 (契约): 追 = "我打算看"(组织关系), 收藏 = "我留下了它"。
 * ⭐ 「在追」显不显示只看后端的 myState.canFollow (哪些作品可追是 library 的业务规则), ⛔ 前端不列类型。
 *   取不到 (myState 缺失) 时不显示 —— 宁可少一个按钮, 也不放一个点了必报错的。
 * ⭐ 「收藏」同理只看 myState.canFavorite (favorite 的白名单; 音声不可收藏) —— 2026-10-20 之前无条件显示,
 *   音声页的「收藏」点了必报 400。⚠️ 访客没有 myState: 照旧显示, 点了去登录 (公开类型都可收藏)。
 */
import { useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { Heart, Play, Plus, Check } from "lucide-react";
import { useTranslations } from "next-intl";
import { addFavorite, followMedia, removeFavorite, unfollowMedia } from "@/api/v2/generated/me/me";
import type { MediaType, MyMediaState } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { episodeLabel } from "./format";
import { useAuthStore } from "@/store/authStore";
import { loginHref } from "@/components/shell/routes";

interface WorkActionsProps {
  mediaType: MediaType;
  mediaId: number;
  myState?: MyMediaState;
  /** 多集作品的"继续看"要显示集号 */
  multiEpisode: boolean;
  onPlay: () => void;
  /** 播放页里主播放入口在播放器上, 这里不再重复放一个 (默认放) */
  showPlay?: boolean;
}

export function WorkActions({ mediaType, mediaId, myState, multiEpisode, onPlay, showPlay = true }: WorkActionsProps) {
  const t = useTranslations("work");
  const [favorited, setFavorited] = useState(!!myState?.isFavorited);
  const [following, setFollowing] = useState(!!myState?.isFollowing);
  const [error, setError] = useState<string | null>(null);
  const authed = useAuthStore((s) => s.isAuthenticated);
  const router = useRouter();
  const pathname = usePathname();

  // ⭐ 看过一部分且没看完 ⇒ 主按钮是"继续看"; 否则是"播放"
  const resumable = !!myState && !myState.isCompleted && ((myState.watchedSeconds ?? 0) > 0 || (myState.episode ?? 0) > 1);
  const playLabel = resumable
    ? multiEpisode && myState?.episode
      ? t("resumeEp", { ep: episodeLabel(myState.episode) })
      : t("resume")
    : t("play");

  async function toggle(on: boolean, set: (v: boolean) => void, doOn: () => Promise<unknown>, doOff: () => Promise<unknown>) {
    // ⭐ 访客: 收藏 / 在追要登录 —— 去登录页, 登录完回到这部作品
    if (!authed) return router.push(loginHref(pathname));
    set(!on);
    setError(null);
    try {
      await (on ? doOff() : doOn());
    } catch {
      set(on); // 失败改回来
      setError(t("actionFailed"));
    }
  }

  const ref = { mediaType, mediaId };
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        {showPlay && (
          <button
            type="button"
            onClick={onPlay}
            className="inline-flex items-center gap-1.5 rounded-full bg-cta-fill px-5 py-2 text-row-title font-semibold text-cta-ink"
          >
            <Play className="size-4 fill-current" />
            {playLabel}
          </button>
        )}
        {(!authed || myState?.canFavorite) && (
          <ToggleButton
            on={favorited}
            onClick={() => toggle(favorited, setFavorited, () => addFavorite(ref), () => removeFavorite(mediaType, mediaId))}
            icon={<Heart className={cn("size-4", favorited && "fill-current")} />}
            label={favorited ? t("favorited") : t("favorite")}
          />
        )}
        {myState?.canFollow && (
        <ToggleButton
          on={following}
          onClick={() => toggle(following, setFollowing, () => followMedia(mediaType, mediaId), () => unfollowMedia(mediaType, mediaId))}
          icon={following ? <Check className="size-4" /> : <Plus className="size-4" />}
          label={following ? t("following") : t("follow")}
        />
        )}
      </div>
      {error && (
        <p role="alert" className="text-caption text-warn">
          {error}
        </p>
      )}
    </div>
  );
}

function ToggleButton({ on, onClick, icon, label }: { on: boolean; onClick: () => void; icon: React.ReactNode; label: string }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border-[0.5px] px-4 py-2 text-row-title transition-colors",
        on ? "border-ink text-ink" : "border-line text-muted hover:text-ink",
      )}
    >
      {icon}
      {label}
    </button>
  );
}
