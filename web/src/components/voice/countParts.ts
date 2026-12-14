import type { VoiceCountPart } from "@/api/v2/generated/model";

/** voice 命名空间的翻译函数 (组件里是 useTranslations("voice"), 测试里是 createTranslator) */
type VoiceT = (key: "countOf" | "episodeNo" | "episodeOf" | "episodeNoOf" | "episodeOfWord", values: Record<string, string | number>) => string;

/**
 * 按库拆开的计数段 → 「9 集 · 127 首」: 段的先后、件数、量词都是后端给的 (VoiceCountPart), 这里只按 voice.countOf 本地化后连起来。
 * ⛔ 不拿总数自己配量词 (跨库时量词不止一个)。没有段时 undefined, 调用方回落到旧写法 (旧版网关不给段)。
 */
export function countPartsText(t: VoiceT, parts?: VoiceCountPart[]): string | undefined {
  if (!parts?.length) return undefined;
  return parts.map((p) => t("countOf", { n: p.count, word: p.measureWord })).join(" · ");
}

/**
 * 「第 N 集」/「第 N 集 / 共 M 集」: 量词是后端按这一集的库给的 episodeMeasureWord (音声「集」、喊麦「首」),
 * 共 M 的 M 是同一系列的件数 (同一库, 量词相同); 旧版网关没给量词时沿用「集」。没有集号 → null。
 */
export function episodeText(t: VoiceT, n: number | undefined, word: string | undefined, total?: number): string | null {
  if (!n) return null;
  if (word) return total ? t("episodeOfWord", { n, total, word }) : t("episodeNoOf", { n, word });
  return total ? t("episodeOf", { n, total }) : t("episodeNo", { n });
}
