/**
 * LRC 歌词解析: "[00:29.32]华灯遮星碍月" → { time: 29.32, text: "华灯遮星碍月" }。
 *
 * ⭐ 这是【展示格式】的解析 (把一段文本排成按时间的行), 不是业务判断, 所以在前端。
 * ⚠️ 一行可以有多个时间戳 ("[00:12.00][01:30.00]副歌"): 同一句在两处出现, 拆成两行。
 * ⚠️ 没有时间戳的行不丢: 整段都没有时间戳时按纯文本原样显示 (⛔ 不假装它能滚动);
 *   夹在时间轴歌词中间的跟随上一行。空时间戳行 ("[02:57.86]" 收尾) 只推进时间, 不出空行。
 */
export interface LyricLine {
  /** 秒; 纯文本歌词为 null */
  time: number | null;
  text: string;
}

const STAMP = /\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]/g;

export function parseLrc(raw: string): { lines: LyricLine[]; timed: boolean } {
  const timedLines: LyricLine[] = [];
  const plain: LyricLine[] = [];
  let last: number | null = null;
  for (const row of raw.split(/\r?\n/)) {
    const stamps = [...row.matchAll(STAMP)];
    const text = row.replace(STAMP, "").trim();
    if (stamps.length === 0) {
      // 元信息行 [ti:xxx] 之类不算歌词
      if (!text || /^\[[a-z]+:/i.test(row.trim())) continue;
      plain.push({ time: null, text });
      // ⚠️ 时间轴歌词里夹着的无时间行 (实测 13,990 行中有 605 行) 跟随上一行, ⛔ 不丢
      if (last !== null) timedLines.push({ time: last + 0.001, text });
      continue;
    }
    for (const m of stamps) {
      const frac = m[3] ? Number(`0.${m[3]}`) : 0;
      last = Number(m[1]) * 60 + Number(m[2]) + frac;
      if (text) timedLines.push({ time: last, text });
    }
  }
  if (timedLines.length === 0) return { lines: plain, timed: false };
  timedLines.sort((a, b) => (a.time ?? 0) - (b.time ?? 0));
  return { lines: timedLines, timed: true };
}

/** 当前应高亮第几行: 最后一个 time ≤ now 的行; 还没到第一句时为 -1 */
export function activeLine(lines: LyricLine[], now: number): number {
  let lo = 0;
  let hi = lines.length - 1;
  let ans = -1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    if ((lines[mid].time ?? 0) <= now) {
      ans = mid;
      lo = mid + 1;
    } else hi = mid - 1;
  }
  return ans;
}
