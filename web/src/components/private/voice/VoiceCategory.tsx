"use client";

/**
 * 音声的分类页 (/private?type=voice) —— 没有封面, 按「出品方 → 季 → 系列」聚合:
 *   矮头部 (一片声纹) →「出品方」胶囊 (选了有分季的出品方再出「季」胶囊) →「只看：全部 / 有声剧 / 喊麦」+ 作者胶囊
 *   → 系列 (卡片网格; 没选到具体某一季时按「出品方 · 季」分组) → 单篇 (两栏的行, 滚动加载)
 * ⭐ 系列清单 (/browse/voice/series) 与单篇 (/browse/voice?singlesOnly=true) 用同一个「成系列」门槛, 不重不漏, 都在后端分;
 *   出品方 / 季的清单、计数、分组与顺序也都由后端给 (/browse/voice/studios、series 的 groups)。
 *   ⛔ 前端不拿音声列表自己分组或重排。只看哪一档 (?sub=) 与出品方 / 季 (见 voiceScope) 写在网址里。
 */
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { listVoice, listVoiceSeries, listVoiceStudios } from "@/api/v2/generated/browse/browse";
import type { ListVoiceVoiceType, VoiceSeriesGroup, VoiceStudioList } from "@/api/v2/generated/model";
import { countPartsText } from "@/components/voice/countParts";
import { ChipRow, ScopeChip, SectionFailure, ShelfRow, useMediaTypeLabel, useSection } from "@/components/desk";
import { patchHref, type HrefPatch } from "@/components/browse/Filters";
import { InfiniteRows } from "@/components/browse/VoiceRows";
import type { TypeSource } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { useFacetName } from "@/components/browse/facetName";
import b from "@/components/browse/Browse.module.css";
import { useCrumbs } from "@/components/shell/chrome";
import { facetHref } from "@/components/shell/routes";
import { useLibraryCounts } from "@/components/shell/useLibraryCounts";
import { PrivateHead } from "../heads/PrivateHead";
import { loadFacetValues, DIRECTORY_LIMIT } from "../sections/FacetRail";
import { VoiceSeriesGrid } from "../sections/VoiceSeries";
import s from "../sections/Sections.module.css";
import { readVoiceScope, voiceScopeKey, voiceScopeParams, voiceScopePatch, type VoiceScope } from "./voiceScope";

const AUTHOR_CHIPS = 8;
const PAGE = 40;

export function VoiceCategory({ src }: { src: TypeSource }) {
  const t = useTranslations("private.voice");
  const tp = useTranslations("private");
  const tb = useTranslations("browse");
  const typeLabel = useMediaTypeLabel();
  const facetName = useFacetName();
  const params = useSearchParams();
  const href = patchHref(privateDomain.homeHref, params);
  const sub = src.subFilters?.find((f) => f.value === params.get("sub"))?.value as ListVoiceVoiceType | undefined;
  const scope = readVoiceScope(params);
  const n = useLibraryCounts()?.get("voice");
  useCrumbs([{ label: tp("title"), href: privateDomain.homeHref }, { label: typeLabel("voice") }]);
  // 头部的数是整个音声的 (不随「只看」与出品方变); 下面的系列网格与单篇按筛选各取各的
  const allSeries = useSection(async () => (await listVoiceSeries({}))?.items.length ?? 0);
  const authors = useSection(() => loadFacetValues("voice", "author", DIRECTORY_LIMIT));
  const studios = useSection(() => listVoiceStudios());
  const seriesN = allSeries.state.status === "loaded" ? allSeries.state.data : undefined;
  const authorList = authors.state.status === "loaded" ? authors.state.data : [];
  const key = `${sub ?? "all"}|${voiceScopeKey(scope)}`;
  return (
    <>
      <PrivateHead
        small
        wave={7}
        eyebrow={tp("title")}
        title={typeLabel("voice")}
        count={n !== undefined ? t("episodesN", { n }) : undefined}
        sub={seriesN !== undefined && authors.state.status === "loaded" ? t("sub", { s: seriesN, a: authorList.length }) : undefined}
      />
      <div className={b.wide}>
        <div className={b.body}>
          {studios.state.status === "loaded" && <StudioChips list={studios.state.data} scope={scope} href={href} />}
          <div className={b.filters}>
            <b>{tb("only")}</b>
            <ChipRow label={tb("only")}>
              <ScopeChip selected={!sub} keepScroll href={href({ sub: null })}>
                {tb("sub.all")}
              </ScopeChip>
              {src.subFilters?.map((f) => (
                <ScopeChip key={f.value} selected={sub === f.value} keepScroll href={href({ sub: f.value })}>
                  {tb(`sub.${f.labelKey}`)}
                </ScopeChip>
              ))}
            </ChipRow>
            {authorList.length > 0 && (
              <>
                <b>{facetName("voice", "author")}</b>
                <ChipRow label={facetName("voice", "author")}>
                  {authorList.slice(0, AUTHOR_CHIPS).map((x) => (
                    <ScopeChip key={x.value} href={facetHref("voice", "author", x.value)} count={x.count}>
                      {x.value}
                    </ScopeChip>
                  ))}
                </ChipRow>
              </>
            )}
          </div>
        </div>
        <SeriesSection key={key} sub={sub} scope={scope} />
        <ShelfRow title={t("singles")} noArrows>
          <InfiniteRows key={key} two studio loadPage={(cursor) => listVoice({ singlesOnly: true, voiceType: sub, ...voiceScopeParams(scope), limit: PAGE, cursor })} />
        </ShelfRow>
      </div>
    </>
  );
}

/**
 * 「出品方」一排 (带作品数, 最后是「其他」= 没有出品方的); 选了有分季的出品方, 下面再出「季」一排。
 * 顺序与计数都是后端给的 (出品方按作品数从多到少, 季从小到大)。
 */
function StudioChips({ list, scope, href }: { list: VoiceStudioList; scope: VoiceScope; href: HrefPatch }) {
  const t = useTranslations("private.voice");
  const tb = useTranslations("browse");
  const tw = useTranslations("work");
  // 出品方 / 季的作品数可能跨两个库: 后端按库拆开给段, 胶囊上照段写「9 集 · 127 首」(旧版网关没给段时只写数)
  const tv = useTranslations("voice");
  if (list.items.length === 0) return null;
  const picked = scope.studio ? list.items.find((x) => x.studio === scope.studio) : undefined;
  const go = (sc: VoiceScope) => href(voiceScopePatch(sc));
  return (
    <>
      <div className={b.filters}>
        <b>{t("studio")}</b>
        <ChipRow label={t("studio")}>
          <ScopeChip selected={!scope.studio && !scope.noStudio} keepScroll href={go({})}>
            {tb("sub.all")}
          </ScopeChip>
          {list.items.map((x) => (
            <ScopeChip key={x.studio} selected={scope.studio === x.studio} keepScroll href={go({ studio: x.studio })} count={countPartsText(tv, x.workCountParts) ?? x.workCount}>
              {x.studio}
            </ScopeChip>
          ))}
          {list.noStudio.workCount > 0 && (
            <ScopeChip selected={!!scope.noStudio} keepScroll href={go({ noStudio: true })} count={countPartsText(tv, list.noStudio.workCountParts) ?? list.noStudio.workCount}>
              {t("otherStudio")}
            </ScopeChip>
          )}
        </ChipRow>
      </div>
      {picked && picked.seasons.length > 0 && (
        <div className={b.filters}>
          <b>{tw("info.seasonNumber")}</b>
          <ChipRow label={tw("info.seasonNumber")}>
            <ScopeChip selected={!scope.seasonNo} keepScroll href={go({ studio: picked.studio })}>
              {tb("sub.all")}
            </ScopeChip>
            {picked.seasons.map((x) => (
              <ScopeChip
                key={x.seasonNo}
                selected={scope.seasonNo === x.seasonNo}
                keepScroll
                href={go({ studio: picked.studio, seasonNo: x.seasonNo })}
                count={countPartsText(tv, x.workCountParts) ?? x.workCount}
              >
                {tw("count.seasonNumber", { n: x.seasonNo })}
              </ScopeChip>
            ))}
          </ChipRow>
        </div>
      )}
    </>
  );
}

/**
 * 系列 (卡片网格): 换「只看」或出品方 / 季时整段重建。
 * 选到具体某一季 = 一整片网格; 否则按后端给的「出品方 · 季」分组, 每组一个小标题。
 * 响应不带 groups (契约上可选, 不带分组的旧服务端) 时退回一整片网格。
 */
function SeriesSection({ sub, scope }: { sub?: ListVoiceVoiceType; scope: VoiceScope }) {
  const t = useTranslations("private.voice");
  const { state, reload } = useSection(async () => (await listVoiceSeries({ voiceType: sub, ...voiceScopeParams(scope) })) ?? { items: [], groups: [] });
  if (state.status === "loaded" && state.data.items.length === 0) return null;
  const data = state.status === "loaded" ? state.data : null;
  return (
    <ShelfRow first title={t("series")} sub={data ? t("seriesSub", { n: data.items.length }) : undefined} noArrows>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : !data || scope.seasonNo || !data.groups ? (
        <VoiceSeriesGrid items={data?.items ?? null} />
      ) : (
        <div className={s.vgroups}>
          {data.groups.map((g) => (
            <section key={`${g.studio ?? ""}#${g.seasonNo ?? ""}`}>
              <GroupTitle group={g} />
              <VoiceSeriesGrid items={g.items} />
            </section>
          ))}
        </div>
      )}
    </ShelfRow>
  );
}

/** 组标题:「步非烟 · 第 2 季」; 没有出品方的组叫「其他」, 没有季的组只写出品方 */
function GroupTitle({ group }: { group: VoiceSeriesGroup }) {
  const t = useTranslations("private.voice");
  const tw = useTranslations("work");
  return <h3 className={s.vgh}>{[group.studio ?? t("otherStudio"), group.seasonNo ? tw("count.seasonNumber", { n: group.seasonNo }) : null].filter(Boolean).join(" · ")}</h3>;
}
