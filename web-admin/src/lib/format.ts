/** 数字千分位。 */
export function fmtNum(n: number | undefined | null): string {
  return (n ?? 0).toLocaleString("zh-CN");
}

/** ISO 时间 → "MM-DD HH:mm" (JST 语义, 数据本就按东京时间写入)。 */
export function fmtTime(iso: string | undefined | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleString("zh-CN", {
    month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
    timeZone: "Asia/Tokyo",
  });
}

/** 媒体类型的中文名 (展示用; 值本身跟 API 保持英文)。与前台 web/messages/zh.json 的叫法一致。 */
export const mediaTypeNames: Record<string, string> = {
  anime: "动漫", drama: "剧集", av: "AV", ura_anime: "里番",
  movie: "电影", threed: "3D", clip: "短剧", album: "音乐专辑",
  voice: "音声",
};

export function mediaTypeName(t: string): string {
  return mediaTypeNames[t] ?? t;
}
