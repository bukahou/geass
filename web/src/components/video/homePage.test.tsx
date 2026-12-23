// 首页的网页原文 (不执行脚本): 带着数据时作品名与封面地址就在里面, 没带到的那块是占位。
import { NextIntlClientProvider } from "next-intl";
import { renderToString } from "react-dom/server";
import { describe, expect, it, vi } from "vitest";
import ja from "../../../messages/ja.json";
import zh from "../../../messages/zh.json";
import type { MediaCard, MediaType } from "@/api/v2/generated/model";
import type { Snapshot } from "@/components/desk/seed";
import type { HomeBlocks } from "./homeBlocks";

vi.mock("next/navigation", () => ({ usePathname: () => "/", useRouter: () => ({ push() {} }), useSearchParams: () => new URLSearchParams() }));
// next.config 的 images.unoptimized: 原样给出地址
vi.mock("next/image", () => ({ getImageProps: ({ src, sizes }: { src: string; sizes?: string }) => ({ props: { src, sizes } }) }));

const { VideoHome } = await import("./VideoHome");

let nextId = 1;
const card = (mediaType: MediaType, title: string, extra: Partial<MediaCard> = {}): MediaCard => {
  const mediaId = nextId++;
  return { mediaType, mediaId, title, coverUrl: `https://cdn.example.com/${mediaType}/${mediaId}/cover.jpg`, ...extra };
};
const full: HomeBlocks = {
  featured: [
    { kind: "today", card: card("movie", "主打的电影", { backdropUrl: "https://cdn.example.com/backdrop.jpg", description: "主打的简介", rating: 8.1 }) },
    { kind: "recent", card: card("anime", "主打的第二部") },
  ],
  tags: { anime: [{ id: 1, name: "冒险", count: 9 }], movie: [{ id: 2, name: "悬疑", count: 4 }] },
  season: { year: 2026, season: "summer", count: 3, cards: [card("anime", "新番一号")] },
  movies: { items: [card("movie", "上映一号")] },
  topAnime: { items: [card("anime", "十佳一号", { rating: 9.1 })] },
  dramas: { items: [card("drama", "剧集一号")] },
  library: { sections: [{ mediaType: "anime", count: 104 }, { mediaType: "movie", count: 57 }] },
};
const snapshotOf = (blocks: Partial<HomeBlocks>): Snapshot<HomeBlocks> =>
  Object.fromEntries(Object.entries(blocks).map(([name, data]) => [name, data && { data, takenAt: Date.now() }]));

const render = (snapshot: Snapshot<HomeBlocks> | null, locale: "zh" | "ja" = "zh") =>
  renderToString(
    <NextIntlClientProvider locale={locale} messages={{ zh, ja }[locale]} timeZone="Asia/Tokyo">
      <VideoHome snapshot={snapshot} />
    </NextIntlClientProvider>,
  );

/** 从「<section 里含这几个字」到这一段结束 */
const sectionWith = (html: string, text: string) => html.split("<section").find((part) => part.includes(text)) ?? "";
const everyCard = [...full.featured.map((x) => x.card), ...full.season!.cards, ...full.movies.items, ...full.topAnime.items, ...full.dramas.items];

describe("首页的网页原文", () => {
  it("带着数据: 每一块的作品名与封面地址都在里面", () => {
    const html = render(snapshotOf(full));
    for (const { title, coverUrl } of everyCard) {
      expect(html).toContain(title);
      expect(html).toContain(coverUrl);
    }
    expect(html).toContain("主打的简介");
    expect(html).toContain("https://cdn.example.com/backdrop.jpg");
    for (const word of ["冒险", "悬疑", "104", "57", "2026 夏季"]) expect(html).toContain(word);
  });

  it("一块没带到: 只有那一块是占位, 别的不受影响", () => {
    const html = render(snapshotOf({ ...full, movies: undefined }));
    expect(html).not.toContain("上映一号");
    expect(sectionWith(html, "最新上映")).toContain('aria-busy="true"');
    for (const title of ["主打的电影", "新番一号", "十佳一号", "剧集一号"]) expect(html).toContain(title);
  });

  it("什么都没带: 主打位与各段都是占位, 照样画得出来", () => {
    const html = render(null);
    expect(html).toContain("最新上映");
    expect(html).toContain('aria-busy="true"');
    expect(html).not.toContain("cdn.example.com");
  });

  it("访客那份主打位标着 data-visitor, 「接着看」的占位也在 (登录的人首帧靠样式换成占位)", () => {
    const html = render(snapshotOf(full));
    expect(sectionWith(html, "主打的电影")).toContain('data-visitor="true"');
    expect(html).toContain("接着看");
  });

  it("懒加载: 主打位的图也不例外 (登录的人那里它藏着, 藏着的不该下载)", () => {
    const eager = [...render(snapshotOf(full)).matchAll(/<img[^>]*>/g)].map(([tag]) => tag).filter((tag) => !tag.includes('loading="lazy"'));
    expect(eager).toEqual([]);
  });

  it("日文界面: 带来的数据照用, 界面上的字是日文", () => {
    const html = render(snapshotOf(full), "ja");
    expect(html).toContain("主打的电影");
    expect(html).toContain(ja.home.today);
    expect(html).not.toContain(zh.home.play);
    expect(html).not.toContain(zh.mediaType.anime);
  });
});
