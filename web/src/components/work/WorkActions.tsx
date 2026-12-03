"use client";

/**
 * 作品页的操作: 播放 · 追番 · 收藏。
 *
 * ⭐ 收藏与在追是【乐观更新】: 点下去立刻变, 失败再改回来并提示。
 *   等服务端返回再变的话, 按钮会有半秒"没反应", 用户会再点一次 —— 于是又切回去了。
 * ⭐ 状态在 useWorkToggles 里, 由作品页持有一份: 头图与播放器下面那一行是同一组按钮的两个位置,
 *   各自持有的话, 在头图上点了收藏再点播放, 播放器下面会显示成"没收藏"。
 * ⭐ 「在追」与「收藏」是两件事 (契约): 追 = "我打算看"(组织关系), 收藏 = "我留下了它"。
 * ⭐ 显不显示只看后端的 myState.canFollow / canFavorite (哪些作品可追 / 可收藏是后端的业务规则), ⛔ 前端不列类型。
 *   取不到 (myState 缺失) 时不显示 —— 宁可少一个按钮, 也不放一个点了必报错的。
 * ⭐ 访客也有这两项 (后端只给能不能, 不给已追 / 已收藏): 按钮照常显示, 点了去登录。
 */
import { useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { Check, Heart, Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { addFavorite, followMedia, removeFavorite, unfollowMedia } from "@/api/v2/generated/me/me";
import type { MediaType, MyMediaState } from "@/api/v2/generated/model";
import { Button } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { loginHref } from "@/components/shell/routes";
import { useAuthStore } from "@/store/authStore";
import { toast } from "@/store/toastStore";
import s from "./WorkActions.module.css";

export interface WorkToggles {
  canFollow: boolean;
  canFavorite: boolean;
  following: boolean;
  favorited: boolean;
  toggleFollow: () => void;
  toggleFavorite: () => void;
}

export function useWorkToggles(mediaType: MediaType, mediaId: number, myState?: MyMediaState): WorkToggles {
  const t = useTranslations("work");
  const [favorited, setFavorited] = useState(!!myState?.isFavorited);
  const [following, setFollowing] = useState(!!myState?.isFollowing);
  const authed = useAuthStore((st) => st.isAuthenticated);
  const router = useRouter();
  const pathname = usePathname();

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

  return {
    canFollow: !!myState?.canFollow,
    canFavorite: !!myState?.canFavorite,
    following,
    favorited,
    toggleFollow: () => toggle(following, setFollowing, () => followMedia(mediaType, mediaId), () => unfollowMedia(mediaType, mediaId), t("followed")),
    toggleFavorite: () => toggle(favorited, setFavorited, () => addFavorite({ mediaType, mediaId }), () => removeFavorite(mediaType, mediaId), t("favoritedToast")),
  };
}

/**
 * 追番 / 收藏两个按钮。
 * dark: 压在深色头图 / 播放器上 (浅色外观下也是深底) —— 换成白字半透明; 缺省跟着外观走。
 */
export function WorkActions({ toggles, dark, size }: { toggles: WorkToggles; dark?: boolean; size?: "sm" }) {
  const t = useTranslations("work");
  const { canFollow, canFavorite, following, favorited } = toggles;
  return (
    <>
      {canFollow && (
        <Button size={size} variant={following ? "on" : "glass"} pressed={following} onClick={toggles.toggleFollow} className={cn(dark && (following ? s.darkOn : s.dark))}>
          {following ? <Check /> : <Plus />}
          {following ? t("following") : t("follow")}
        </Button>
      )}
      {canFavorite && (
        <Button size={size} variant={favorited ? "on" : "glass"} pressed={favorited} onClick={toggles.toggleFavorite} className={cn(dark && (favorited ? s.darkOn : s.dark))}>
          <Heart fill={favorited ? "currentColor" : "none"} />
          {favorited ? t("favorited") : t("favorite")}
        </Button>
      )}
    </>
  );
}
