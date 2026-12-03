"use client";

/**
 * 视频分类页 (/video?type=anime|movie|drama): 头部 (代表作铺底 + 类名 + 视图页签) + 当前视图的内容。
 * 视图的清单见 views.ts; 卡长什么样、列表从哪取见领域配置 (browse/domains.ts)。
 *
 * ⚠️ 网址里没有合法的 type (手改的 / 过时的) → 回首页, ⛔ 不猜一个默认类型。
 */
import { useEffect, type ReactNode } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import type { MediaType, Season } from "@/api/v2/generated/model";
import { useMediaTypeLabel, useSection } from "@/components/desk";
import { parseSeason, parseTag, patchHref } from "@/components/browse/Filters";
import { TypeWall, type WallOrder } from "@/components/browse/TypeWall";
import { sourceOf, type TypeSource } from "@/components/browse/domain";
import { videoDomain } from "@/components/browse/domains";
import b from "@/components/browse/Browse.module.css";
import { useCrumbs } from "@/components/shell/chrome";
import { loadReleased, loadSeasons } from "../catalog";
import { useSeasonName } from "../season";
import { AnimeRating, AnimeSeasons } from "./AnimeViews";
import { CategoryHero } from "./CategoryHero";
import { AnimeRecommend, MovieRecommend } from "./Recommend";
import { resolveView, type ViewKey } from "./views";

/** 各类的「推荐」 */
const RECOMMEND: Partial<Record<MediaType, () => ReactNode>> = { anime: AnimeRecommend, movie: MovieRecommend };

/** 墙视图不筛选时按什么顺序列 */
const WALL_ORDER: Partial<Record<ViewKey, WallOrder>> = { released: "released", recent: "latest", rating: "rated", tags: "latest", all: "latest" };

export function CategoryPage() {
  const params = useSearchParams();
  const router = useRouter();
  const src = sourceOf(videoDomain, params.get("type"));
  useEffect(() => {
    if (!src) router.replace(videoDomain.homeHref);
  }, [src, router]);
  if (!src) return null;
  // ⭐ key: 换类型时整页重建 —— 筛选状态与已加载的卡片一并清空, 旧类型的东西不会闪一下
  return <TypePage key={src.mediaType} src={src} params={params} />;
}

function TypePage({ src, params }: { src: TypeSource; params: URLSearchParams }) {
  const typeLabel = useMediaTypeLabel();
  const type = src.mediaType;
  const view = resolveView(type, params);
  useCrumbs([{ label: typeLabel(type) }]);
  const href = patchHref("/video", params);
  const tag = parseTag(params.get("tag"));
  const sub = useHeroSub(type, view);

  const Recommend = RECOMMEND[type];
  let body: ReactNode;
  if (view === "home" && Recommend) body = <Recommend />;
  else if (view === "season") body = <AnimeSeasons season={parseSeason(params.get("season"))} href={href} />;
  else if (view === "rating" && type === "anime") body = <AnimeRating completed={params.get("completed")} href={href} />;
  else
    body = (
      <TypeWall
        src={src}
        order={WALL_ORDER[view] ?? "latest"}
        tag={tag}
        href={href}
        tagPatch={view === "all" ? undefined : { view }}
        chips={view !== "all" || tag !== null}
        big={view === "all"}
      />
    );

  return (
    <>
      <CategoryHero type={type} view={view} sub={sub} />
      <div className={b.wide}>{view === "home" ? body : <div className={b.body}>{body}</div>}</div>
    </>
  );
}

/**
 * 头部那一句: 推荐视图带一点当下的事实 (动画: 本季几部新番; 电影: 最新上映的是哪部), 其余视图说明顺序。
 * ⭐ 事实取自页面上同一份清单 (sharedLoad, 不多发请求); 取不到就不写这句。
 */
function useHeroSub(type: MediaType, view: ViewKey): string | undefined {
  const t = useTranslations("browse");
  const seasonName = useSeasonName();
  const fact = HOME_FACT[type];
  const { state } = useSection(async () => (view === "home" && fact ? fact() : null), view === "home" ? 1 : 0);
  if (view !== "home") return t(`viewHint.${type}.${view}`);
  const f = state.status === "loaded" ? state.data : null;
  if (!f) return undefined;
  return f.kind === "season" ? t("seasonFact", { year: f.year, season: seasonName(f.season), n: f.n }) : t("releasedFact", { title: f.title });
}

type HomeFact = { kind: "season"; year: number; season: Season; n: number } | { kind: "released"; title: string };

const HOME_FACT: Partial<Record<MediaType, () => Promise<HomeFact | null>>> = {
  anime: async () => {
    const x = (await loadSeasons())[0];
    return x ? { kind: "season", year: x.year, season: x.season, n: x.count } : null;
  },
  movie: async () => {
    const c = (await loadReleased("movie"))?.items[0];
    return c ? { kind: "released", title: c.title } : null;
  },
};
