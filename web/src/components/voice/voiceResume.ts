/**
 * 音声的续播与播放记录上报 —— 每集一条 (一个 voice id 就是一部), 与视频的单集作品 (电影) 同一套判据 (work/usePlayback)。
 */
import type { MyMediaState } from "@/api/v2/generated/model";
import type { PlaybackTarget } from "@/components/work/usePlaybackReporter";

/**
 * 这一集从哪接着放: 听过、没听完、这次取得到进度才续; 否则 undefined (从头)。
 * ⭐ 「听完」由后端判 (isCompleted), ⛔ 前端不按百分比另算。
 */
export function resumeAtOf(myState?: MyMediaState): number | undefined {
  if (!myState || myState.isCompleted || myState.progressUnavailable) return undefined;
  return myState.watchedSeconds || undefined;
}

/** 上报到哪 (单集资源不带集号, 后端记第 1 集); 进度这次取不到就不报 —— ⛔ 照常上报会用从头放的位置覆盖库里的真实进度 */
export function reportOf(mediaId: number, myState?: MyMediaState): PlaybackTarget | undefined {
  return myState?.progressUnavailable ? undefined : { mediaType: "voice", mediaId };
}
