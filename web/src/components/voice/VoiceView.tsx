"use client";

/**
 * 音声作品页 /private/voice/{id} —— 纯音频, ⛔ 不用视频播放器:
 *
 *   ┌ 深色头部 (一片声纹 + 强调色的光) ──────────────────────┐
 *   │ ┌大声纹┐  音声 · 出品方 · 第 N 季 · 系列名                  │
 *   │ │(按 id)│  作品名                                          │
 *   │ └──────┘  作者 · 第 2 集 / 共 3 集 · 31 分钟 · 有声剧         │
 *   │           [▶ 播放（按系列顺序）] [+ 加入播放列表]           │
 *   └──────────────────────────────────────────────────────┘
 *   同一系列 (行, 本集高亮)                  ┌ 简介 + 题材 ┐
 *   这位作者的其它音声 · 其它相关组 (同题材 …)
 *
 * ⭐ 播放走全站音频播放器 (播放条 / 全屏页 / 媒体互斥都现成)。
 * ⭐ 不续播、不记播放记录、不能收藏 (收藏按钮看后端的 canFavorite, 音声恒为否)。
 * ⭐ 有系列就按系列顺序成队列, 从本集开始; 系列卡片不带播放地址 → 每一集轮到时才取 (Track.load),
 *   ⛔ 不为建队列把每一集的详情都拉一遍。
 * ⭐ 同一系列 = 详情的 volumes (后端排好: 集号正序, 缺集号的排最后, 含本集), ⛔ 前端不重排。
 * ⭐ 作者一个名字一个链接 (卡片的 cast = 后端按「、」拆开的名字; author 是原样的拼接串, ⛔ 不在前端切)。
 * ⭐ 出品方 (卡片的 maker) 与季链接到音声分类页并选好筛选 (见 private/voice/voiceScope);
 *   系列名不是链接 —— 同页下方就列着整个系列 (按出品方 + 系列名认的, 见详情的 volumes)。
 */
import Link from "next/link";
import { ListPlus, Play } from "lucide-react";
import { useTranslations } from "next-intl";
import { getVoiceRelated, listVoiceAuthorWorks } from "@/api/v2/generated/browse/browse";
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaCard, MediaDetail, RelatedResponse } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, ChipRow, ScopeChip, SectionFailure, useSection } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { RowList } from "@/components/browse/VoiceRows";
import { privateDomain } from "@/components/browse/domains";
import { Wave } from "@/components/private/heads/PrivateHead";
import { voiceScopeHref } from "@/components/private/voice/voiceScope";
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
  // 同一系列由详情的 volumes 给, related 里的 sameSeries 那组 (给旧客户端留着) 不再重复列
  const others = related?.groups.filter((g) => g.key !== "sameSeries" && g.items.length) ?? [];
  const authors = card.cast ?? [];
  const meta = [
    // 「第 2 集 / 共 3 集」: 集号是后端给的 episodeNo (⛔ 不拿排序位置冒充集号), 总数是同一系列的件数
    card.episodeNo && series.length > 1 ? t("episodeOf", { n: card.episodeNo, total: series.length }) : card.episodeNo ? t("episodeNo", { n: card.episodeNo }) : null,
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
        {state.data.total !== undefined && <span>{t("episodes", { n: state.data.total })}</span>}
      </div>
      <RowList items={state.data.items} two />
    </section>
  );
}

/** 「其它音声」列几集 */
const AUTHOR_WORKS = 8;
