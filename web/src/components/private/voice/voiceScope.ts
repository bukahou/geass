/**
 * 音声分类页的「出品方 / 季」筛选在网址里的写法 —— 分类页 (读、改) 与作品页 (链接过来) 共用这一份。
 *
 *   ?studio=<出品方>            选了某个出品方 (取值 = /browse/voice/studios 给的 studio 原样)
 *   ?studio=<出品方>&season=<n> 再选了它的某一季
 *   ?nostudio=1                 「其他」= 没有出品方的作品
 *
 * ⭐ 与 ?sub= 同样写在网址里: 可分享、可后退。⛔ 不用某个特殊的出品方名表示「其他」(会和真名撞)。
 */
import { privateDomain } from "@/components/browse/domains";

export interface VoiceScope {
  studio?: string;
  seasonNo?: number;
  noStudio?: boolean;
}

const P = { studio: "studio", season: "season", noStudio: "nostudio" } as const;

/** 从网址读筛选; 不合法的取值当作没给 (「其他」优先于出品方, 季只在选了出品方时有效) */
export function readVoiceScope(params: URLSearchParams): VoiceScope {
  if (params.get(P.noStudio) === "1") return { noStudio: true };
  const studio = params.get(P.studio) || undefined;
  if (!studio) return {};
  const n = Number(params.get(P.season));
  return Number.isInteger(n) && n > 0 ? { studio, seasonNo: n } : { studio };
}

/** 筛选 → 网址参数的改动 (给 patchHref 用: null = 删掉这个参数) */
export function voiceScopePatch(scope: VoiceScope): Record<string, string | null> {
  return {
    [P.studio]: scope.studio ?? null,
    [P.season]: scope.studio && scope.seasonNo ? String(scope.seasonNo) : null,
    [P.noStudio]: scope.noStudio ? "1" : null,
  };
}

/** 作品页 → 分类页并选好出品方 (与季) */
export function voiceScopeHref(scope: VoiceScope): string {
  const base = privateDomain.browseHref("voice"); // 已带 ?type=voice
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(voiceScopePatch(scope))) if (v !== null) q.set(k, v);
  const extra = q.toString();
  return extra ? `${base}&${extra}` : base;
}

/** 接口参数 (/browse/voice 与 /browse/voice/series 同一组) */
export function voiceScopeParams(scope: VoiceScope): { studio?: string; seasonNo?: number; noStudio?: boolean } {
  return { studio: scope.studio, seasonNo: scope.seasonNo, noStudio: scope.noStudio || undefined };
}

/** 换筛选时整段重建用的 key */
export function voiceScopeKey(scope: VoiceScope): string {
  return scope.noStudio ? "~other" : `${scope.studio ?? ""}#${scope.seasonNo ?? ""}`;
}
