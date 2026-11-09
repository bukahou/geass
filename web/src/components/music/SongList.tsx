"use client";

/**
 * 全部歌曲 (/music/songs) —— 按歌去重的完整清单, 滚到底自动加载。
 *
 * ⭐ 去重是后端做的 (契约: 同一首歌收在多张专辑里也只出现一次, ⛔ 去重不放客户端)。
 * ⭐ 点哪首, 就以【已加载的这些歌】为队列从那首开始放 ——
 *   ⛔ 不为了"队列完整"把剩下的页全翻完: 那是把全库拉下来, 小前端禁止。
 * ⭐ 「最新入库 / 最新发布」切换 (用户 2026-11-09 裁定 D4c), 选择写在网址 ?sort=released:
 *   最新入库 = /browse/song; 最新发布 = /browse/song/released (按所在专辑最早的发行日)。
 */
import { Suspense, useEffect, useRef } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { listReleasedByType, listSongs } from "@/api/v2/generated/browse/browse";
import { ScopeChip, SectionEmpty, SectionFailure, useInfiniteCards } from "@/components/desk";
import { PageHeader } from "@/components/shell/PageHeader";
import { SongRows } from "./SongRows";

export function SongList() {
  // ⚠️ 用了 useSearchParams, 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <SongListInner />
    </Suspense>
  );
}

function SongListInner() {
  const t = useTranslations("music.songs");
  const tb = useTranslations("browse");
  const router = useRouter();
  const released = useSearchParams().get("sort") === "released";
  // ⭐ key 随顺序变: 换顺序整张清单重建, 游标与已加载的歌一并清空
  return (
    <>
      <PageHeader title={t("title")} sub={t("sub")} />
      <div className="mx-auto w-full max-w-[1600px] px-4 py-6 min-[900px]:px-8">
        <div role="group" aria-label={tb("sort.label")} className="mb-4 flex gap-2">
          <ScopeChip selected={!released} onClick={() => router.push("/music/songs", { scroll: false })}>
            {tb("sort.added")}
          </ScopeChip>
          <ScopeChip selected={released} onClick={() => router.push("/music/songs?sort=released", { scroll: false })}>
            {tb("sort.released")}
          </ScopeChip>
        </div>
        <SongPages key={released ? "released" : "added"} released={released} />
      </div>
    </>
  );
}

function SongPages({ released }: { released: boolean }) {
  const t = useTranslations("music.songs");
  const { items, status, fetchNext } = useInfiniteCards((cursor) =>
    released ? listReleasedByType("song", { limit: 50, cursor }) : listSongs({ limit: 50, cursor }),
  );
  const sentinel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = sentinel.current;
    if (!el || status !== "idle") return;
    const io = new IntersectionObserver((e) => e[0]?.isIntersecting && fetchNext(), { rootMargin: "600px 0px" });
    io.observe(el);
    return () => io.disconnect();
  }, [status, fetchNext]);

  return (
    <>
      {status === "failed" && items.length === 0 && <SectionFailure onRetry={fetchNext} />}
      {status === "done" && items.length === 0 && <SectionEmpty>{t("empty")}</SectionEmpty>}
      {items.length > 0 && (
        <section className="rounded-card border-[0.5px] border-line bg-raised p-4">
          <SongRows songs={items} showDate={released} />
        </section>
      )}
      <div ref={sentinel} aria-hidden className="h-px" />
      {status === "loading" && <p className="py-6 text-center text-caption text-muted">{t("loadingMore")}</p>}
      {status === "failed" && items.length > 0 && <SectionFailure onRetry={fetchNext} />}
    </>
  );
}
