"use client";

/**
 * 音声作品页 /private/voice/{id} —— 纯音频, ⛔ 不用视频播放器:
 *
 *   ┌ 深色头部 (一片声纹 + 强调色的光) ──────────────────────┐
 *   │ ┌大声纹┐  音声 · 出品方 · 第 N 季 · 系列名                  │
 *   │ │(按 id)│  作品名                                          │
 *   │ └──────┘  作者 · 第 2 集 / 共 3 集 · 31 分钟 · 有声剧         │
 *   │           [▶ 播放（按系列顺序）] [+ 加入播放列表]           │
 *   │           我的评分 ★★★★☆ 4 星 清除 (后端说能打分才有)          │
 *   └──────────────────────────────────────────────────────┘
 *   同一系列 (行, 本集高亮)                  ┌ 简介 + 题材 ┐
 *   这位作者的其它音声 · 其它相关组 (同题材 …)
 *
 * ⭐ 播放走全站音频播放器 (播放条 / 全屏页 / 媒体互斥都现成)。
 * ⭐ 记播放记录、续播 (每集一条, 与视频的单集作品同一套: 开始播放 / 进度经播放条上报; 没听完的从上次的位置接着放,
 *   按钮写「从 mm:ss 接着听」), 收藏 (按钮只看后端的 canFavorite)。进度这次取不到 (progressUnavailable) ⇒ 不续播、不上报。
 * ⭐ 有系列就按系列顺序成队列, 从本集开始; 系列卡片不带播放地址 → 每一集轮到时才取 (Track.load, 连同那一集的续播位置),
 *   ⛔ 不为建队列把每一集的详情都拉一遍。
 * ⭐ 带 ?play=1 进来 (「接着看」/ 观看历史的行) 直接开始放, 与视频作品页相同; 放起来后把参数去掉 (刷新不会再放一遍)。
 * ⭐ 同一系列 = 详情的 volumes (后端排好: 集号正序, 缺集号的排最后, 含本集), ⛔ 前端不重排。
 * ⭐ 作者一个名字一个链接 (卡片的 cast = 后端按「、」拆开的名字; author 是原样的拼接串, ⛔ 不在前端切)。
 * ⭐ 出品方 (卡片的 maker) 与季链接到音声分类页并选好筛选 (见 private/voice/voiceScope);
 *   系列名不是链接 —— 同页下方就列着整个系列 (按出品方 + 系列名认的, 见详情的 volumes)。
 */
import Link from "next/link";
import { useEffect, useRef } from "react";
import { usePathname, useRouter } from "next/navigation";
import { ListPlus, Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { getVoiceRelated, listVoiceAuthorWorks } from "@/api/v2/generated/browse/browse";
import type { MediaCard, MediaDetail, RelatedResponse } from "@/api/v2/generated/model";
import { countPartsText, episodeText } from "./countParts";
import { BlockSkeleton, Button, ChipRow, ScopeChip, SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { RowList } from "@/components/browse/VoiceRows";
import { privateDomain } from "@/components/browse/domains";
import { Wave } from "@/components/private/heads/PrivateHead";
import { MyRating } from "@/components/rating/MyRating";
import { voiceScopeHref } from "@/components/private/voice/voiceScope";
import { useCrumbs } from "@/components/shell/chrome";
import { facetHref } from "@/components/shell/routes";
import { WorkActions, useWorkToggles } from "@/components/work/WorkActions";
import a from "@/components/work/WorkActions.module.css";
import { clockText, formatDuration } from "@/components/work/format";
import { currentTrack, usePlayerStore, type Track } from "@/store/playerStore";
import { toast } from "@/store/toastStore";
import { VoiceArt } from "./VoiceArt";
import { loadVoiceDetail } from "./voiceDetail";
import { reportOf, resumeAtOf } from "./voiceResume";
import s from "./Voice.module.css";

function voiceTrack(card: MediaCard, detail?: MediaDetail): Track {
  return {
    key: `voice-${card.mediaId}`,
    title: card.title,
    artist: card.author,
    coverUrl: card.coverUrl,
    src: detail?.episodes[0]?.url ?? "",
    durationSeconds: card.durationSeconds,
    kind: "voice",
    voiceId: card.mediaId,
    series: card.series,
    description: detail?.description,
    report: reportOf(card.mediaId, detail?.myState),
    startAt: resumeAtOf(detail?.myState),
    load: detail
      ? undefined
      : async () => {
          const d = await loadVoiceDetail(card.mediaId);
          return { src: d.episodes[0]?.url ?? "", description: d.description, report: reportOf(card.mediaId, d.myState), startAt: resumeAtOf(d.myState) };
        },
  };
}

export function VoiceView({ mediaId }: { mediaId: number }) {
  const t = useTranslations("voice");
  const tp = useTranslations("private");
  const { state, reload } = useSection(async () => {
    const [detail, related] = await Promise.all([loadVoiceDetail(mediaId), getVoiceRelated(mediaId).catch(() => undefined)]);
    return { detail, related };
  }, mediaId);
  const title = state.status === "loaded" ? state.data.detail.card.title : undefined;
  useCrumbs([{ label: tp("title"), href: privateDomain.homeHref }, { label: t("label"), href: privateDomain.browseHref("voice") }, ...(title ? [{ label: title }] : [])]);

  if (state.status === "loading")
    return (
      <div aria-busy="true">
        <section className={s.hero}>
          <div className={s.in}>
            <i className={s.skArt} />
          </div>
        </section>
        <div className={s.body}>
          <BlockSkeleton height={240} />
        </div>
      </div>
    );
  if (state.status === "failed")
    return (
      <div className={s.body}>
        <SectionFailure onRetry={reload} />
      </div>
    );
  return <VoiceBody detail={state.data.detail} related={state.data.related} />;
}

function VoiceBody({ detail, related }: { detail: MediaDetail; related?: RelatedResponse }) {
  const t = useTranslations("voice");
  const tw = useTranslations("work");
  const tb = useTranslations("browse");
  const tp = useTranslations("private");
  const playQueue = usePlayerStore((st) => st.playQueue);
  const enqueue = usePlayerStore((st) => st.enqueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);
  const { card } = detail;
  const toggles = useWorkToggles("voice", card.mediaId, detail.myState);
  const playable = !!detail.episodes[0]?.url;
  const series = detail.volumes ?? [];
  const queue = (series.length ? series : [card]).map((c) => voiceTrack(c, c.mediaId === card.mediaId ? detail : undefined));
  const hereIndex = Math.max(0, queue.findIndex((tr) => tr.voiceId === card.mediaId));
  const resumeAt = resumeAtOf(detail.myState);
  const playLabel = !playable ? tw("unavailable") : resumeAt ? t("resumeFrom", { time: clockText(resumeAt) }) : series.length > 1 ? t("playSeries") : tw("play");
  useAutoPlay(playable, () => playQueue(queue, hereIndex), nowKey === `voice-${card.mediaId}`);
  const others = related?.groups.filter((g) => g.items.length) ?? [];
  const authors = card.cast ?? [];
  const meta = [
    // 「第 2 集 / 共 3 集」: 集号是后端给的 episodeNo (⛔ 不拿排序位置冒充集号), 总数是同一系列的件数; 量词按库由后端给 (喊麦「首」)
    episodeText(t, card.episodeNo, card.episodeMeasureWord, series.length > 1 ? series.length : undefined),
    formatDuration(card.durationSeconds, tw),
    card.voiceType ? tb(`sub.${card.voiceType}`) : null,
  ].filter(Boolean) as string[];

  return (
    <>
      <section className={s.hero}>
        <Wave seed={card.mediaId} className={s.wave} />
        <div className={s.in}>
          <VoiceArt id={card.mediaId} big />
          <div className={s.info}>
            <span className={s.kind}>
              <Link href={privateDomain.browseHref("voice")}>{t("label")}</Link>
              {card.maker && (
                <>
                  <i className={s.sep} aria-hidden />
                  <Link href={voiceScopeHref({ studio: card.maker })}>{card.maker}</Link>
                </>
              )}
              {card.seasonNo && (
                <>
                  <i className={s.sep} aria-hidden />
                  {card.maker ? (
                    <Link href={voiceScopeHref({ studio: card.maker, seasonNo: card.seasonNo })}>{tw("count.seasonNumber", { n: card.seasonNo })}</Link>
                  ) : (
                    <span>{tw("count.seasonNumber", { n: card.seasonNo })}</span>
                  )}
                </>
              )}
              {card.series && (
                <>
                  <i className={s.sep} aria-hidden />
                  <span>{card.series}</span>
                </>
              )}
            </span>
            <h1 className={cn([...card.title].length > LONG_TITLE && s.long)}>{card.title}</h1>
            {(card.author || meta.length > 0) && (
              <div className={s.meta}>
                {authors.length > 0
                  ? authors.map((name, i) => (
                      <span key={name}>
                        {i > 0 && tp("listSep")}
                        <Link href={facetHref("voice", "author", name)}>{name}</Link>
                      </span>
                    ))
                  : card.author}
                {card.author && meta.length > 0 && " · "}
                {meta.join(" · ")}
              </div>
            )}
            <div className={s.acts}>
              <Button variant="pri" className={a.pri} disabled={!playable} onClick={() => playQueue(queue, hereIndex)}>
                {playable && <Play fill="currentColor" strokeWidth={0} />}
                {playLabel}
              </Button>
              {playable && (
                <Button
                  className={a.dark}
                  onClick={() => {
                    enqueue([queue[hereIndex]]);
                    toast(t("queued"));
                  }}
                >
                  <ListPlus />
                  {t("enqueue")}
                </Button>
              )}
              <WorkActions toggles={toggles} dark />
            </div>
            <MyRating mediaType="voice" mediaId={card.mediaId} className={s.rate} />
          </div>
        </div>
      </section>

      <div className={s.body}>
        <div className={s.lists}>
          <section>
            <div className={s.blkH}>
              <h2>{series.length > 1 ? t("sameSeries") : t("thisEpisode")}</h2>
              {series.length > 1 && (
                <span>
                  {/* 量词按库 (音声「集」、喊麦「首」) 由后端给; 旧版网关没给时沿用「集」 */}
                  {detail.volumesMeasureWord ? t("countOf", { n: series.length, word: detail.volumesMeasureWord }) : t("episodes", { n: series.length })}
                </span>
              )}
            </div>
            <ol className={s.rows}>
              {(series.length > 1 ? series : [card]).map((c, i) => {
                const here = c.mediaId === card.mediaId;
                const playing = nowKey === `voice-${c.mediaId}`;
                const row = (
                  <>
                    <span className={s.art}>
                      <VoiceArt id={c.mediaId} />
                    </span>
                    <span className={s.rowT}>
                      <b className={cn(playing && s.hl)}>{c.title}</b>
                      <small>{[c.author, episodeText(t, c.episodeNo, c.episodeMeasureWord), here ? t("thisOne") : null].filter(Boolean).join(" · ")}</small>
                    </span>
                    <span className={s.du}>{c.durationSeconds ? clockText(c.durationSeconds) : ""}</span>
                  </>
                );
                return (
                  <li key={c.mediaId}>
                    {here ? (
                      <button type="button" className={cn(s.row, s.here)} disabled={!playable} onClick={() => playQueue(queue, i)} aria-current="true">
                        {row}
                      </button>
                    ) : (
                      <Link href={`/private/voice/${c.mediaId}`} className={s.row}>
                        {row}
                      </Link>
                    )}
                  </li>
                );
              })}
            </ol>
          </section>
          {card.author && <AuthorWorks author={card.author} id={card.mediaId} />}
          {others.map((g) => (
            <section key={g.key}>
              <div className={s.blkH}>
                <h2>{tw.has(`related.${g.key}`) ? tw(`related.${g.key}`) : g.label}</h2>
                <span>{g.value}</span>
              </div>
              <RowList items={g.items} two />
            </section>
          ))}
        </div>
        <aside className={s.intro}>
          <h2>{t("intro")}</h2>
          {detail.description ? <p className={s.pre}>{detail.description}</p> : <p className={s.none}>{t("noIntro")}</p>}
          {detail.tags.length > 0 && (
            <div className={s.tags}>
              <ChipRow label={tw("tags")}>
                {detail.tags.map((tag) => (
                  <ScopeChip key={tag.id} href={facetHref("voice", "tag", String(tag.id), undefined, tag.name)}>
                    {tag.name}
                  </ScopeChip>
                ))}
              </ChipRow>
            </div>
          )}
        </aside>
      </div>
      <p className={s.rule}>{t("rules")}</p>
    </>
  );
}

/** 超过这么多字的标题小一档 */
const LONG_TITLE = 22;

/**
 * 带 ?play=1 进来就开始放 (「接着看」/ 观看历史的行都这样链过来, 与视频作品页相同), 然后把参数去掉。
 * ⚠️ 读 window.location 而不是 useSearchParams: 后者要求整页包一层 Suspense, 这里只在挂载后读一次。
 * ⚠️ 这一集已经在放 (从播放条点回来) 就不重放, 只去掉参数。
 */
function useAutoPlay(playable: boolean, start: () => void, alreadyPlaying: boolean) {
  const router = useRouter();
  const pathname = usePathname();
  const done = useRef(false);
  useEffect(() => {
    if (done.current || new URLSearchParams(window.location.search).get("play") !== "1") return;
    done.current = true;
    if (playable && !alreadyPlaying) start();
    router.replace(pathname, { scroll: false });
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在挂载后看一次
  }, []);
}

/**
 * 这位作者的其它音声 (/browse/voice/{id}/author-works): 后端按拆开的名字任一位匹配, 已去掉本集与同系列各集。
 * ⭐ 标题写原样的作者串, 旁边的集数是后端给的 total; 列表取前 8 集 (两栏的行)。没有就整段不出现。
 */
function AuthorWorks({ author, id }: { author: string; id: number }) {
  const t = useTranslations("voice");
  const { state } = useSection(() => listVoiceAuthorWorks(id, { limit: AUTHOR_WORKS }), id);
  if (state.status !== "loaded" || !state.data?.items.length) return null;
  return (
    <section>
      <div className={s.blkH}>
        <h2>{t("authorMore", { author })}</h2>
        {/* 作者的作品可能跨两个库: 按后端拆开的段写「9 集 · 127 首」; 旧版网关没给段时沿用「N 集」 */}
        {state.data.total !== undefined && <span>{countPartsText(t, state.data.totalParts) ?? t("episodes", { n: state.data.total })}</span>}
      </div>
      <RowList items={state.data.items} two />
    </section>
  );
}

/** 「其它音声」列几集 */
const AUTHOR_WORKS = 8;
