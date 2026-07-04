/**
 * LRC 歌词解析器 (零依赖)。
 * 输入 tracks.lyrics 原文 (LRCLIB 回填: 带 [mm:ss.xx] 时间轴的 LRC 或纯文本),
 * 输出结构化行列表; 无时间标签时 synced=false (前端降级整段展示)。
 */

export interface LrcLine {
  /** 该行开始时间 (秒) */
  time: number;
  text: string;
}

export interface ParsedLyrics {
  /** 是否带时间轴 (决定同步滚动 or 静态展示) */
  synced: boolean;
  lines: LrcLine[];
}

/** [mm:ss.xx] / [mm:ss] 时间标签 (一行可有多个标签共享同一句词) */
const TIME_TAG = /\[(\d{1,2}):(\d{1,2})(?:[.:](\d{1,3}))?\]/g;

export function parseLyrics(raw: string | undefined | null): ParsedLyrics | null {
  if (!raw || !raw.trim()) return null;

  const lines: LrcLine[] = [];
  let hasTimeTag = false;

  for (const rawLine of raw.split("\n")) {
    const tags = [...rawLine.matchAll(TIME_TAG)];
    if (tags.length === 0) continue;
    hasTimeTag = true;

    const text = rawLine.replace(TIME_TAG, "").trim();
    if (!text) continue; // 纯时间空行 (间奏) 不渲染

    for (const t of tags) {
      const min = Number(t[1]);
      const sec = Number(t[2]);
      // 毫秒段按位数补齐 (".5"=500ms, ".50"=500ms, ".500"=500ms)
      const frac = t[3] ? Number(t[3].padEnd(3, "0")) / 1000 : 0;
      lines.push({ time: min * 60 + sec + frac, text });
    }
  }

  if (!hasTimeTag) {
    // 纯文本歌词: 按行拆, time 无意义
    const plain = raw
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean)
      .map((text) => ({ time: 0, text }));
    return plain.length > 0 ? { synced: false, lines: plain } : null;
  }

  lines.sort((a, b) => a.time - b.time);
  return lines.length > 0 ? { synced: true, lines } : null;
}

/** 当前播放时间对应的行下标 (最后一个 time <= currentTime 的行; 无则 -1) */
export function activeLyricIndex(lines: LrcLine[], currentTime: number): number {
  let active = -1;
  for (let i = 0; i < lines.length; i++) {
    if (lines[i].time <= currentTime + 0.2) {
      active = i;
    } else {
      break;
    }
  }
  return active;
}
