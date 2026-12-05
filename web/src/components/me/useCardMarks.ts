"use client";

/**
 * 登录后卡片上的小记号: 「在追」/「已收藏」—— 登录不换版面, 只在内容上加这几个字。
 *
 * ⭐ 批量查: 每一类一次 /me/follows/status 与 /me/favorites/status (各最多 100 个), ⛔ 不每张卡打一次。
 * ⭐ 只查接口接受的类型 (meTypes 的白名单), ⛔ 不发注定 400 的请求。
 * ⭐ 列表是滚动加载的: 新来的卡才查, 已查过的不重查。访客不查 (没有"我")。
 * ⚠️ 取不到就不显示记号 —— 它是锦上添花, ⛔ 不因此报错。
 */
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { checkFavorites, checkFollows } from "@/api/v2/generated/me/me";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import { useAuthStore } from "@/store/authStore";
import { FAVORITE_TYPES, FOLLOW_TYPES } from "./meTypes";

type Mark = { follow?: boolean; fav?: boolean };
const keyOf = (c: Pick<MediaCard, "mediaType" | "mediaId">) => `${c.mediaType}-${c.mediaId}`;
const BATCH = 100;

function chunks<T>(xs: T[], n: number): T[][] {
  const out: T[][] = [];
  for (let i = 0; i < xs.length; i += n) out.push(xs.slice(i, i + n));
  return out;
}

export function useCardMarks(cards: MediaCard[] | null | undefined): (card: MediaCard) => string | undefined {
  const t = useTranslations("marks");
  const authed = useAuthStore((st) => st.isAuthenticated);
  const [marks, setMarks] = useState<Map<string, Mark>>(new Map());
  const asked = useRef<Set<string>>(new Set());
  const ids = (cards ?? []).map(keyOf).join(",");

  useEffect(() => {
    if (!authed || !cards?.length) return;
    const fresh = cards.filter((c) => !asked.current.has(keyOf(c)));
    if (!fresh.length) return;
    fresh.forEach((c) => asked.current.add(keyOf(c)));
    const byType = new Map<MediaType, number[]>();
    for (const c of fresh) byType.set(c.mediaType, [...(byType.get(c.mediaType) ?? []), c.mediaId]);
    const merge = (mediaType: MediaType, hit: number[], field: keyof Mark) =>
      setMarks((m) => {
        const next = new Map(m);
        for (const id of hit) next.set(`${mediaType}-${id}`, { ...next.get(`${mediaType}-${id}`), [field]: true });
        return next;
      });
    const all = (set: { base: MediaType[]; adult: MediaType[] }) => [...set.base, ...set.adult];
    for (const [mediaType, list] of byType) {
      for (const part of chunks(list, BATCH)) {
        const idsParam = part.join(",");
        if (all(FOLLOW_TYPES).includes(mediaType))
          checkFollows({ mediaType, ids: idsParam }).then((r) => merge(mediaType, r?.followedIds ?? [], "follow"), () => {});
        if (all(FAVORITE_TYPES).includes(mediaType))
          checkFavorites({ mediaType, ids: idsParam }).then((r) => merge(mediaType, r?.favoritedIds ?? [], "fav"), () => {});
      }
    }
    // ⚠️ 依赖用 ids 串而不是数组本身: 调用方每次渲染都可能给一个新数组
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authed, ids]);

  // 退出登录: 记号清掉, 下次登录重查
  useEffect(() => {
    if (authed) return;
    asked.current = new Set();
    setMarks(new Map());
  }, [authed]);

  return (card) => {
    const m = marks.get(keyOf(card));
    if (m?.follow) return t("following");
    if (m?.fav) return t("favorited");
    return undefined;
  };
}
