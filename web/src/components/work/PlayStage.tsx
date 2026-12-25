"use client";

/**
 * 点了播放 (或带 ?play=1 进来) 之后, 头图换成播放器。
 *
 *   ┌ 深色舞台 (背后是封面氛围光) ───────────────────────────┐
 *   │ [ 播放器 (浏览器原生控件) ]              [ 选集 28 ]   │
 *   │ 葬送的芙莉莲  第 9 集 · 断頭台のアウラ   [下一集][在追][收藏][加入片单][收起播放器] │
 *   └──────────────────────────────────────────────────────┘
 *
 * ⭐ 播放器是浏览器原生控件 (见 VideoPlayer), ⛔ 不自绘控制条。
 * ⭐ 一集放完自动接下一集; 「收起播放器」回到头图 (网址去掉 play)。
 */
import { useTranslations } from "next-intl";
import { ChevronsUp, SkipForward } from "lucide-react";
import type { MediaDetail } from "@/api/v2/generated/model";
import { Button, SIZES, imageAttrs } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { CollectButton } from "@/components/collections/CollectButton";
import type { CollectTarget } from "@/components/collections/useWorkCollections";
import { EpisodePanel } from "./EpisodePanel";
import { formatDuration } from "./format";
import type { Playback } from "./usePlayback";
import { VideoPlayer } from "./VideoPlayer";
import { WorkActions, type WorkToggles } from "./WorkActions";
import a from "./WorkActions.module.css";
import s from "./PlayStage.module.css";

interface PlayStageProps {
  detail: MediaDetail;
  pb: Playback;
  toggles: WorkToggles;
  collect: CollectTarget;
  seen: (num: number) => boolean;
}

export function PlayStage({ detail, pb, toggles, collect, seen }: PlayStageProps) {
  const t = useTranslations("work");
  const { card, myState } = detail;
  const { current, next, multi } = pb;
  const epText = current && (current.title ? t("epTitled", { ep: current.num, title: current.title }) : t("epN", { ep: current.num }));
  return (
    <section className={s.stage}>
      {card.coverUrl && <img {...imageAttrs(card.coverUrl, SIZES.thumb)} alt="" aria-hidden className={s.amb} />}
      <div className={cn(s.stageIn, !multi && s.solo)}>
        <div className={s.player}>
          {current && (
            <VideoPlayer key={current.url} src={current.url} target={pb.target} startAt={pb.startAt} onEnded={next ? () => pb.play(next.num) : undefined} />
          )}
        </div>
        {multi && (
          <EpisodePanel
            episodes={detail.episodes}
            current={current?.num}
            seen={seen}
            resumeEp={pb.resumeEp}
            resumeAt={pb.resumeAt}
            completed={card.isCompleted}
            onPick={pb.play}
          />
        )}
      </div>
      {myState?.progressUnavailable && <p className={s.note}>{t("progressUnavailable")}</p>}
      <div className={s.bar}>
        <div className={s.what}>
          <b>{card.title}</b>
          <span>{multi ? epText : formatDuration(card.durationSeconds, t)}</span>
        </div>
        <div className={s.acts}>
          {next && (
            <Button size="sm" className={a.dark} onClick={() => pb.play(next.num)}>
              <SkipForward />
              {t("nextEp")}
            </Button>
          )}
          <WorkActions toggles={toggles} dark size="sm" />
          <CollectButton collect={collect} size="sm" />
          <Button size="sm" className={a.dark} onClick={pb.stop}>
            <ChevronsUp />
            {t("closePlayer")}
          </Button>
        </div>
      </div>
    </section>
  );
}
