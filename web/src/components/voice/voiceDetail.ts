/**
 * 取一集音声的详情 —— 作品页与播放队列都从这里取, 顺带把里面的「我的评分」交给全站那一份 (rating/ratings.ts)。
 */
import { getMediaDetail } from "@/api/v2/generated/detail/detail";
import type { MediaDetail } from "@/api/v2/generated/model";
import { ratings } from "@/components/rating/ratings";

export async function loadVoiceDetail(id: number): Promise<MediaDetail> {
  // 详情在路上时可能又改了评分, 晚回来的旧值不能盖掉它
  const readAt = ratings.readStart();
  const detail = await getMediaDetail("voice", id);
  ratings.accept("voice", id, detail.myState, readAt, detail.card.voiceType);
  return detail;
}
