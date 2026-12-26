/**
 * 从哪开始放 —— 后端判好的 (myState.resumeEpisode / resumeSeconds), 视频与音声共用。
 *
 * ⛔ 这里不按「看完没有 / 看到第几秒 / 第几集」另判一遍, 只把后端给的位置对到网址点名的那一集上。
 * ⭐ 放哪一集就从那一集自己上次的位置开始 —— 从头放的话, 几秒后的上报就把它原来的进度冲掉了。
 * ⭐ 后端没给 (访客 / 进度这次取不到 / 对方还是旧版本) = 不知道从哪放: 从头放, 且【不上报】——
 *   ⛔ 照常上报会用从头播放的位置覆盖库里的真实进度。
 */
import type { Episode, MediaDetail, MyMediaState, ProgressResult } from "@/api/v2/generated/model";

export interface StartPoint {
  current?: Episode;
  /** 上次看到、可以接着看的那一集 (只有多集作品说第几集) */
  resumeEp?: number;
  /** 接着放的位置 (秒); 从头放时为 undefined */
  resumeAt?: number;
  /** 播放器从哪一秒开始: 正要放的这一集自己上次的位置; 从头放时没有 */
  startAt?: number;
}

/** 后端说了从哪放 —— 只有这时才上报进度 */
export const knowsStart = (myState?: MyMediaState): boolean => myState?.resumeSeconds !== undefined;

/** 这次打开页面之后报过进度的各集 (按集号): 后端每次上报都回答, 比打开时取的那一份新 */
export type SavedEpisodes = ReadonlyMap<number, ProgressResult>;

/** 记下一次回答。⚠️ 没说下次从第几秒放的 (对方是旧版本) 不记: 记了会盖住手里有的位置, 变成从头放再把它报上去 */
export function rememberSaved(old: SavedEpisodes, episode: number | undefined, result: ProgressResult): SavedEpisodes {
  return result.resumeSeconds === undefined ? old : new Map(old).set(episode ?? 1, result);
}

/** 这一集我看到哪了: 有没有看完、再放从第几秒开始 */
export function myEpisode(ep: Episode, saved?: SavedEpisodes): { isCompleted?: boolean; resumeSeconds?: number } {
  const mine = saved?.get(ep.num) ?? ep.myProgress;
  return { isCompleted: mine?.isCompleted, resumeSeconds: mine?.resumeSeconds };
}

/** @param picked 网址里点名的那一集 (?ep=) */
export function startPointOf({ episodes, myState }: Pick<MediaDetail, "episodes" | "myState">, picked?: number, saved?: SavedEpisodes): StartPoint {
  const resumeEpisode = myState?.resumeEpisode;
  const resumeAt = myState?.resumeSeconds || undefined;
  const fromStart = !resumeAt && resumeEpisode === episodes[0]?.num;
  const current = episodes.find((e) => e.num === picked) ?? episodes.find((e) => e.num === resumeEpisode) ?? episodes[0];
  return {
    current,
    resumeEp: episodes.length > 1 && !fromStart ? resumeEpisode : undefined,
    resumeAt,
    startAt: current && knowsStart(myState) ? ((myEpisode(current, saved).resumeSeconds ?? (current.num === resumeEpisode ? resumeAt : 0)) || undefined) : undefined,
  };
}
