"use client";

/**
 * 这部作品在我哪几张片单里 (作品页持有一份, 头图与播放器下面的按钮共用)。
 *
 * ⭐ 按钮上要写「已加入片单」, 所以不能等点开才取; 但它不着急, 等浏览器空下来再取一次。
 *   只有登录的人、能加入片单的作品才取, 访客不发请求。
 */
import { useEffect, useMemo } from "react";
import type { MediaType } from "@/api/v2/generated/model";
import { useAuthStore } from "@/store/authStore";
import { collectionRequests, createWorkCollections, type WorkCollections } from "./workCollections";

export interface CollectTarget {
  /** 能不能加入片单 (后端的 myState.canCollect; 取不到按不能) */
  can: boolean;
  /** 访客没有 (点了去登录) */
  mine: WorkCollections | null;
}

/** 浏览器空下来再做, 最多等这么久 */
const IDLE_TIMEOUT_MS = 3000;

function whenIdle(run: () => void): () => void {
  // Safari 没有 requestIdleCallback
  if (!("requestIdleCallback" in window)) {
    const timer = setTimeout(run, 800);
    return () => clearTimeout(timer);
  }
  const id = requestIdleCallback(run, { timeout: IDLE_TIMEOUT_MS });
  return () => cancelIdleCallback(id);
}

export function useWorkCollections(mediaType: MediaType, mediaId: number, canCollect?: boolean): CollectTarget {
  const userId = useAuthStore((st) => (st.isAuthenticated ? st.user?.id : undefined));
  const can = !!canCollect;
  // 换了账号就换一份
  const mine = useMemo(() => (can && userId ? createWorkCollections(collectionRequests(mediaType, mediaId)) : null), [can, userId, mediaType, mediaId]);
  useEffect(() => (mine ? whenIdle(() => void mine.load()) : undefined), [mine]);
  return { can, mine };
}
