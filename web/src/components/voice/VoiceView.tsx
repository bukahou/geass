"use client";

/**
 * 音声作品页 /private/voice/{id} —— 纯音频, ⛔ 不用视频播放器:
 *
 *   ┌ 深色头部 (一片声纹 + 强调色的光) ──────────────────────┐
 *   │ ┌大声纹┐  音声 · 系列名                                   │
 *   │ │(按 id)│  作品名                                          │
 *   │ └──────┘  作者 · 第 2 集 / 共 3 集 · 31 分钟                │
 *   │           [▶ 播放（按系列顺序）] [+ 加入播放列表]           │
 *   └──────────────────────────────────────────────────────┘
 *   同一系列 (行, 本集高亮)                  ┌ 简介 + 题材 ┐
 *   这位作者的其它单篇 · 其它相关组 (同题材 …)
 *
 * ⭐ 播放走全站音频播放器 (播放条 / 全屏页 / 媒体互斥都现成)。
 * ⭐ 不续播、不记播放记录、不能收藏 (收藏按钮看后端的 canFavorite, 音声恒为否)。
 * ⭐ 有系列就按系列顺序成队列, 从本集开始; 系列卡片不带播放地址 → 每一集轮到时才取 (Track.load),
 *   ⛔ 不为建队列把每一集的详情都拉一遍。
 * ⚠️ 系列顺序按集号; 缺集号的排最后 (实测有两集没有集号), 同号按 id。
 */
import Link from "next/link";
import { ListPlus, Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { getVoiceRelated, listVoice } from "@/api/v2/generated/browse/browse";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaCard, MediaDetail, RelatedResponse } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, ChipRow, ScopeChip, SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { RowList } from "@/components/browse/VoiceRows";
import { privateDomain } from "@/components/browse/domains";
import { Wave } from "@/components/private/heads/PrivateHead";
import { useCrumbs } from "@/components/shell/chrome";
import { facetHref } from "@/components/shell/routes";
import { WorkActions, useWorkToggles } from "@/components/work/WorkActions";
import a from "@/components/work/WorkActions.module.css";
import { clockText, formatDuration } from "@/components/work/format";
import { currentTrack, usePlayerStore, type Track } from "@/store/playerStore";
import { toast } from "@/store/toastStore";
import { VoiceArt } from "./VoiceArt";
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
    // ⛔ 不带 report / 不续播: 音声不记播放记录 (history 服务的类型白名单也没有 voice, 报上去必然 400)
    load: detail
      ? undefined
      : async () => {
          const d = await getMediaDetail("voice", card.mediaId);
          return { src: d.episodes[0]?.url ?? "", description: d.description };
        },
  };
}

/** 本集 + 同系列, 按集号排 (缺集号的最后) */
function seriesOrder(here: MediaCard, related?: RelatedResponse): MediaCard[] {
  const group = related?.groups.find((g) => g.key === "sameSeries");
  if (!group?.items.length) return [];
  return [here, ...group.items.filter((c) => c.mediaId !== here.mediaId)].sort(
    (x, y) => (x.episodeNo ?? 1e9) - (y.episodeNo ?? 1e9) || x.mediaId - y.mediaId,
  );
}

export function VoiceView({ mediaId }: { mediaId: number }) {
  const t = useTranslations("voice");
  const tp = useTranslations("private");
  const { state, reload } = useSection(async () => {
    const [detail, related] = await Promise.all([getMediaDetail("voice", mediaId), getVoiceRelated(mediaId).catch(() => undefined)]);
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
  const playQueue = usePlayerStore((st) => st.playQueue);
  const enqueue = usePlayerStore((st) => st.enqueue);
  const nowKey = usePlayerStore((st) => currentTrack(st)?.key);
  const { card } = detail;
  const toggles = useWorkToggles("voice", card.mediaId, detail.myState);
  const playable = !!detail.episodes[0]?.url;
  const series = seriesOrder(card, related);
  const queue = (series.length ? series : [card]).map((c) => voiceTrack(c, c.mediaId === card.mediaId ? detail : undefined));
  const hereIndex = Math.max(0, queue.findIndex((tr) => tr.voiceId === card.mediaId));
  const others = related?.groups.filter((g) => g.key !== "sameSeries" && g.items.length) ?? [];
  const meta = [
    card.author,
    // 「第 2 集 / 共 3 集」: 集号是后端给的 episodeNo (⛔ 不拿排序位置冒充集号), 总数是同一系列的件数
    card.episodeNo && series.length > 1 ? t("episodeOf", { n: card.episodeNo, total: series.length }) : card.episodeNo ? t("episodeNo", { n: card.episodeNo }) : null,
    formatDuration(card.durationSeconds, tw),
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
              {card.series && (
                <>
                  <i className={s.sep} aria-hidden />
                  <Link href={facetHref("voice", "series", card.series)}>{card.series}</Link>
                </>
              )}
            </span>
            <h1 className={cn([...card.title].length > LONG_TITLE && s.long)}>{card.title}</h1>
            {meta.length > 0 && <div className={s.meta}>{meta.join(" · ")}</div>}
            <div className={s.acts}>
              <Button variant="pri" className={a.pri} disabled={!playable} onClick={() => playQueue(queue, hereIndex)}>
                {playable && <Play fill="currentColor" strokeWidth={0} />}
                {!playable ? tw("unavailable") : series.length > 1 ? t("playSeries") : tw("play")}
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
          </div>
        </div>
      </section>

      <div className={s.body}>
        <div className={s.lists}>
          <section>
            <div className={s.blkH}>
              <h2>{series.length > 1 ? t("sameSeries") : t("thisEpisode")}</h2>
              {series.length > 1 && <span>{t("episodes", { n: series.length })}</span>}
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
                      <small>{[c.author, c.episodeNo ? t("episodeNo", { n: c.episodeNo }) : null, here ? t("thisOne") : null].filter(Boolean).join(" · ")}</small>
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
          {card.author && <AuthorSingles author={card.author} current={card.mediaId} />}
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
 * 这位作者的单篇 (/browse/voice?author=&singlesOnly=true, 后端按作者拆开精确匹配)。
 * ⚠️ 多人合作的作者串 (「小烟、小琳」) 不切分 (契约), 原样带去匹配不到 ⇒ 这一段不出现。
 * ⭐ 本集若也是单篇会在列表里 (⛔ 前端不过滤), 用高亮标出; 只有本集一条时不出这一段。
 */
function AuthorSingles({ author, current }: { author: string; current: number }) {
  const t = useTranslations("voice");
  const { state } = useSection(async () => (await listVoice({ author, singlesOnly: true, limit: 12 }))?.items ?? []);
  if (state.status !== "loaded" || state.data.length === 0 || (state.data.length === 1 && state.data[0].mediaId === current)) return null;
  return (
    <section>
      <div className={s.blkH}>
        <h2>{t("authorMore", { author })}</h2>
      </div>
      <RowList items={state.data} current={current} two />
    </section>
  );
}
