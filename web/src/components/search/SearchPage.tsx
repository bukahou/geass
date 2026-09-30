"use client";

/**
 * 搜索 (/search?q=) —— 跨全部类型, 结果按类型分组。
 *
 * ⭐ 权限、分组、每组放哪几条【全由后端决定】(/api/v2/search): 只返回调用者有权看的类型,
 *   前端不判断权限、不排序、不合并。组的顺序就是后端给的顺序。
 * ⭐ 音声后端额外搜简介 (它没封面、标题短, 简介是唯一可靠的检索面) —— 前端无需知道这件事。
 * ⭐ 关键词在网址里: 可分享、可收藏、后退回到上一次搜索。
 * ⚠️ 输入停 300ms 才搜 (防抖): 每敲一个字发一次请求, 慢的旧请求还可能晚于新请求返回, 把结果盖回去 ——
 *   后者由 useSection 的"迟到的旧响应不覆盖新状态"兜住。
 * ⚠️ 契约: q 长度 1–100, 超出的截断而不是让后端 400。
 */
import Link from "next/link";
import { Suspense, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Play, Search } from "lucide-react";
import { useTranslations } from "next-intl";
import { searchAll } from "@/api/v2/generated/search/search";
import type { MediaCard, SearchGroup } from "@/api/v2/generated/model";
import { MediaCardTile, SectionEmpty, SectionFailure, useMediaTypeLabel, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { PageHeader } from "@/components/shell/PageHeader";
import { workHref } from "@/components/shell/routes";
import { usePlayerStore } from "@/store/playerStore";
import { songToTrack } from "@/components/music/songTrack";
import { cardSubtitle } from "@/components/video/cardSubtitle";

const MAX_Q = 100;
const PER_GROUP = 20;

export function SearchPage() {
  // ⚠️ useSearchParams 必须包在 Suspense 里, 否则静态预渲染整页报错
  return (
    <Suspense>
      <SearchContent />
    </Suspense>
  );
}

function SearchContent() {
  const t = useTranslations("search");
  const router = useRouter();
  const pathname = usePathname();
  const q = (useSearchParams().get("q") ?? "").trim().slice(0, MAX_Q);
  const [draft, setDraft] = useState(q);
  const input = useRef<HTMLInputElement>(null);

  useEffect(() => input.current?.focus(), []);

  // 防抖: 停止输入 300ms 后写进网址 (replace: 打字过程不该堆历史条目)
  useEffect(() => {
    const next = draft.trim().slice(0, MAX_Q);
    if (next === q) return;
    const timer = setTimeout(() => router.replace(next ? `${pathname}?q=${encodeURIComponent(next)}` : pathname, { scroll: false }), 300);
    return () => clearTimeout(timer);
  }, [draft, q, router, pathname]);

  return (
    <>
      <PageHeader title={t("title")} />
      <div className="mx-auto flex w-full max-w-[1400px] flex-col gap-8 px-4 py-6 min-[900px]:px-8">
        <label className="flex items-center gap-3 rounded-full border-[0.5px] border-line bg-raised px-4 py-2.5 focus-within:border-ink">
          <Search className="size-5 shrink-0 text-muted" />
          <input
            ref={input}
            type="search"
            value={draft}
            maxLength={MAX_Q}
            onChange={(e) => setDraft(e.target.value)}
            placeholder={t("placeholder")}
            aria-label={t("title")}
            className="min-w-0 flex-1 bg-transparent text-row-title text-ink outline-none placeholder:text-faint"
          />
        </label>
        {q ? <Results key={q} q={q} /> : <p className="py-10 text-center text-caption text-muted">{t("hint")}</p>}
      </div>
    </>
  );
}

function Results({ q }: { q: string }) {
  const t = useTranslations("search");
  const { state, reload } = useSection(async () => (await searchAll({ q, limit: PER_GROUP }))?.groups ?? []);
  if (state.status === "loading") return <div className="skeleton h-40 rounded-card" aria-busy="true" />;
  if (state.status === "failed") return <SectionFailure onRetry={reload} />;
  const groups = state.data.filter((g) => g.items.length > 0);
  if (groups.length === 0) return <SectionEmpty>{t("empty", { q })}</SectionEmpty>;
  return (
    <div className="flex flex-col gap-10">
      {groups.map((g) => (
        <GroupSection key={g.mediaType} group={g} />
      ))}
    </div>
  );
}

function GroupSection({ group }: { group: SearchGroup }) {
  const typeLabel = useMediaTypeLabel();
  return (
    <section className="flex flex-col gap-4">
      <header className="flex items-baseline gap-2">
        <h2 className="font-serif text-section font-extrabold text-ink">{typeLabel(group.mediaType)}</h2>
        <span className="font-mono text-numeric text-faint">{group.items.length}</span>
      </header>
      {group.mediaType === "song" ? <SongRows items={group.items} /> : <CardGrid items={group.items} />}
    </section>
  );
}

function CardGrid({ items }: { items: MediaCard[] }) {
  const tb = useTranslations("browse");
  return (
    <ul className="grid grid-cols-[repeat(auto-fill,minmax(132px,1fr))] gap-x-4 gap-y-6 min-[900px]:grid-cols-[repeat(auto-fill,minmax(164px,1fr))]">
      {items.map((c) => (
        <li key={`${c.mediaType}-${c.mediaId}`}>
          <Link href={workHref(c.mediaType, c.mediaId)} className="group block">
            <MediaCardTile card={c} subtitle={cardSubtitle(c, tb)} />
          </Link>
        </li>
      ))}
    </ul>
  );
}

/** 歌曲不是独立页面 (它是专辑里的一首) —— 点一下直接放, 以这一组搜索结果为队列 */
function SongRows({ items }: { items: MediaCard[] }) {
  const playQueue = usePlayerStore((s) => s.playQueue);
  const tracks = items.flatMap((c) => {
    const tr = songToTrack(c);
    return tr ? [tr] : [];
  });
  return (
    <ul className="grid grid-cols-1 gap-x-6 min-[900px]:grid-cols-2">
      {items.map((c) => {
        const idx = tracks.findIndex((tr) => tr.key === `song-${c.mediaId}`);
        return (
          <li key={c.mediaId}>
            <button
              type="button"
              disabled={idx < 0}
              onClick={() => playQueue(tracks, idx)}
              className={cn("flex w-full items-center gap-3 border-b-[0.5px] border-hairline px-2 py-2 text-left hover:bg-sunken disabled:opacity-50")}
            >
              <Play className="size-4 shrink-0 fill-current text-muted" />
              <span className="flex min-w-0 flex-col">
                <span className="truncate text-row-title text-ink">{c.title}</span>
                <span className="truncate text-card-sub text-faint">{[c.artist, c.albums?.[0]?.title].filter(Boolean).join(" · ")}</span>
              </span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}
