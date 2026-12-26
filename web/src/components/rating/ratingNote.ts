import type { RatingLevel, VoiceType } from "@/api/v2/generated/model";

/** rating 命名空间的翻译函数 (组件里是 useTranslations("rating"), 测试里是 createTranslator) */
type RatingT = (key: "notRecommended", values: { kind: string }) => string;

/**
 * 选到这一星时的说明; 不用说明的 undefined。
 * ⭐ 哪几星「以后不再推荐」由后端说 (notRecommended), 字按界面语言写; 量词看是音声的哪个库。
 * ⚠️ 旧版网关不给 notRecommended: 照用它给的那句 note (只有中文)。
 */
export function ratingNote(t: RatingT, level: RatingLevel | undefined, voiceType: VoiceType | undefined): string | undefined {
  if (level?.notRecommended === undefined) return level?.note;
  return level.notRecommended ? t("notRecommended", { kind: voiceType ?? "other" }) : undefined;
}
