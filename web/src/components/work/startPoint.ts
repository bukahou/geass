/**
 * 从哪开始放 —— 后端判好的 (myState.resumeEpisode / resumeSeconds), 视频与音声共用。
 *
 * ⛔ 这里不按「看完没有 / 看到第几秒 / 第几集」另判一遍, 只把后端给的位置对到网址点名的那一集上。
 * ⭐ 后端没给 (访客 / 进度这次取不到 / 对方还是旧版本) = 不知道从哪放: 从头放, 且【不上报】——
 *   ⛔ 照常上报会用从头播放的位置覆盖库里的真实进度。
 */
import type { Episode, MediaDetail, MyMediaState } from "@/api/v2/generated/model";

export interface StartPoint {
  current?: Episode;
  /** 上次看到、可以接着看的那一集 (只有多集作品说第几集) */
  resumeEp?: number;
  /** 接着放的位置 (秒); 从头放时为 undefined */
  resumeAt?: number;
  /** 播放器从哪一秒开始 (网址点名了别的集时没有) */
  startAt?: number;
}

/** 后端说了从哪放 —— 只有这时才上报进度 */
export const knowsStart = (myState?: MyMediaState): boolean => myState?.resumeSeconds !== undefined;

/** @param picked 网址里点名的那一集 (?ep=) */
export function startPointOf({ episodes, myState }: Pick<MediaDetail, "episodes" | "myState">, picked?: number): StartPoint {
  const resumeEpisode = myState?.resumeEpisode;
  const resumeAt = myState?.resumeSeconds || undefined;
  const fromStart = !resumeAt && resumeEpisode === episodes[0]?.num;
  const current = episodes.find((e) => e.num === picked) ?? episodes.find((e) => e.num === resumeEpisode) ?? episodes[0];
  return {
    current,
    resumeEp: episodes.length > 1 && !fromStart ? resumeEpisode : undefined,
    resumeAt,
    startAt: current?.num === resumeEpisode ? resumeAt : undefined,
  };
}
