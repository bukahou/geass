"use client";

/**
 * 作品页的操作: 播放 · 追番 · 收藏。
 *
 * ⭐ 收藏与在追是【乐观更新】: 点下去立刻变, 失败再改回来并提示。
 *   等服务端返回再变的话, 按钮会有半秒"没反应", 用户会再点一次 —— 于是又切回去了。连点怎么发请求见 workToggle.ts。
 * ⭐ 状态在 useWorkToggles 里, 由作品页持有一份: 头图与播放器下面那一行是同一组按钮的两个位置,
 *   各自持有的话, 在头图上点了收藏再点播放, 播放器下面会显示成"没收藏"。
 * ⭐ 「在追」与「收藏」是两件事 (契约): 追 = "我打算看"(组织关系), 收藏 = "我留下了它"。
 * ⭐ 显不显示只看后端的 myState.canFollow / canFavorite (哪些作品可追 / 可收藏是后端的业务规则), ⛔ 前端不列类型。
 *   取不到 (myState 缺失) 时不显示 —— 宁可少一个按钮, 也不放一个点了必报错的。
 * ⭐ 访客也有这两项 (后端只给能不能, 不给已追 / 已收藏): 按钮照常显示, 点了去登录。
 */
import { useEffect, useRef, useState } from "react";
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
import { createWorkToggle, type ToggleRequests } from "./workToggle";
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
  const favorite = useToggle(!!myState?.isFavorited, { turnOn: () => addFavorite({ mediaType, mediaId }), turnOff: () => removeFavorite(mediaType, mediaId) }, t("favoritedToast"));
  const follow = useToggle(!!myState?.isFollowing, { turnOn: () => followMedia(mediaType, mediaId), turnOff: () => unfollowMedia(mediaType, mediaId) }, t("followed"));
  const authed = useAuthStore((st) => st.isAuthenticated);
  const router = useRouter();
  const pathname = usePathname();
  // ⭐ 访客: 收藏 / 在追要登录 —— 去登录页, 登录完回到这部作品
  const orLogin = (flip: () => void) => () => (authed ? flip() : router.push(loginHref(pathname)));

  return {
    canFollow: !!myState?.canFollow,
    canFavorite: !!myState?.canFavorite,
    following: follow.on,
    favorited: favorite.on,
    toggleFollow: orLogin(follow.flip),
    toggleFavorite: orLogin(favorite.flip),
  };
}

/** 作品页持有的一个开关。换一部作品时整页重建, 所以请求只认第一次给的 */
function useToggle(initial: boolean, requests: ToggleRequests, done: string) {
  const t = useTranslations("work");
  const [on, setOn] = useState(initial);
  // 提示的文字跟着界面语言走, 说的时候再取
  const say = useRef({ done, failed: "" });
  useEffect(() => {
    say.current = { done, failed: t("actionFailed") };
  });
  const [toggle] = useState(() => createWorkToggle(initial, requests, { show: setOn, turnedOn: () => toast(say.current.done), failed: () => toast(say.current.failed) }));
  // ⚠️ 只在换了账号时停; 离开这一页不停 —— 刚点的最后一下还要写完
  useEffect(() => useAuthStore.subscribe((now, before) => now.user?.id !== before.user?.id && toggle.stop()), [toggle]);
  return { on, flip: toggle.flip };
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
