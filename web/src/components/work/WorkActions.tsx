"use client";

/**
 * 作品页的操作: 播放 / 接着看 · 在追 · 收藏。
 *
 * ⭐ 收藏与在追是【乐观更新】: 点下去立刻变, 失败再改回来并提示。
 *   等服务端返回再变的话, 按钮会有半秒"没反应", 用户会再点一次 —— 于是又切回去了。
 * ⭐ 「在追」与「收藏」是两件事 (契约): 追 = "我打算看"(组织关系), 收藏 = "我留下了它"。
 * ⭐ 「追番」显不显示只看后端的 myState.canFollow (哪些作品可追是 library 的业务规则), ⛔ 前端不列类型。
 *   取不到 (myState 缺失) 时不显示 —— 宁可少一个按钮, 也不放一个点了必报错的。
 * ⭐ 「收藏」同理只看 myState.canFavorite (音声不可收藏)。
 * ⭐ 访客也有这两项 (后端只给能不能, 不给已追 / 已收藏): 按钮照常显示, 点了去登录。
 */
import { useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { Check, Heart, Play, Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { addFavorite, followMedia, removeFavorite, unfollowMedia } from "@/api/v2/generated/me/me";
import type { MediaType, MyMediaState } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { loginHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { toast } from "@/store/toastStore";
import { episodeLabel } from "./format";

interface WorkActionsProps {
  mediaType: MediaType;
  mediaId: number;
  myState?: MyMediaState;
  /** 多集作品的"接着看"要显示集号 */
  multiEpisode: boolean;
  /** 没有可播放的集时为 undefined (按钮不出现) */
  onPlay?: () => void;
}

export function WorkActions({ mediaType, mediaId, myState, multiEpisode, onPlay }: WorkActionsProps) {
  const t = useTranslations("work");
  const [favorited, setFavorited] = useState(!!myState?.isFavorited);
  const [following, setFollowing] = useState(!!myState?.isFollowing);
  const authed = useAuthStore((st) => st.isAuthenticated);
  const router = useRouter();
  const pathname = usePathname();

  // ⭐ 看过一部分且没看完 ⇒ 主按钮是"接着看"; 否则是"播放"
  const resumable = !!myState && !myState.isCompleted && ((myState.watchedSeconds ?? 0) > 0 || (myState.episode ?? 0) > 1);
  const playLabel = resumable ? (multiEpisode && myState?.episode ? t("resumeEp", { ep: episodeLabel(myState.episode) }) : t("resume")) : multiEpisode ? t("fromFirst") : t("play");

  async function toggle(on: boolean, set: (v: boolean) => void, doOn: () => Promise<unknown>, doOff: () => Promise<unknown>, done: string) {
    // ⭐ 访客: 收藏 / 在追要登录 —— 去登录页, 登录完回到这部作品
    if (!authed) return router.push(loginHref(pathname));
    set(!on);
    try {
      await (on ? doOff() : doOn());
      if (!on) toast(done);
    } catch {
      set(on); // 失败改回来
      toast(t("actionFailed"));
    }
  }

  const ref = { mediaType, mediaId };
  return (
    <>
      {onPlay && (
        <Button variant="pri" onClick={onPlay}>
          <Play fill="currentColor" strokeWidth={0} />
          {playLabel}
        </Button>
      )}
      {myState?.canFollow && (
        <Button
          variant={following ? "on" : "glass"}
          pressed={following}
          onClick={() => toggle(following, setFollowing, () => followMedia(mediaType, mediaId), () => unfollowMedia(mediaType, mediaId), t("followed"))}
        >
          {following ? <Check /> : <Plus />}
          {following ? t("following") : t("follow")}
        </Button>
      )}
      {myState?.canFavorite && (
        <Button
          variant={favorited ? "on" : "glass"}
          pressed={favorited}
          onClick={() => toggle(favorited, setFavorited, () => addFavorite(ref), () => removeFavorite(mediaType, mediaId), t("favoritedToast"))}
        >
          <Heart fill={favorited ? "currentColor" : "none"} />
          {favorited ? t("favorited") : t("favorite")}
        </Button>
      )}
    </>
  );
}
