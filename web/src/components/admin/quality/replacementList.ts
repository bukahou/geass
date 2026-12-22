/**
 * 换源清单 —— 复制出去给入库脚本用: 一部一行, 制表符隔开「类型、编号、标题、画面大小、码率」(编号就是脚本要的 replace_id)。
 * ⚠️ 清单总带真实标题, 不跟着私密开关: 是管理员自己拿去找片源的。界面上在按钮旁边说明。
 */
import type { AdminQualityItem, AdminQualitySelectionItem, MediaType } from "@/api/v2/generated/model";

export function replacementText(items: AdminQualitySelectionItem[], typeName: (t: MediaType) => string): string {
  return items
    .map((it) => [typeName(it.mediaType), it.mediaId, it.title.trim().replace(/\s+/g, " "), it.width ? `${it.width}×${it.height}` : "", `${it.bitrateK}k`].join("\t"))
    .join("\n");
}

/** 列表里的一行 → 清单里的一项; 还没量的不能标, 也就不能选 */
export function selectionOf({ work, quality }: AdminQualityItem): AdminQualitySelectionItem | null {
  if (!quality.measured || quality.bitrateK === undefined) return null;
  const { mediaType, mediaId, title } = work;
  return { mediaType, mediaId, title, width: quality.width, height: quality.height, bitrateK: quality.bitrateK };
}

/**
 * 复制到剪贴板。内容还在路上时也要在点击的当下就发起 (Safari 只认点击里的那一次), 所以把 Promise 交给浏览器去等。
 * 内容取不到、或浏览器不让写, 都会抛出。
 */
export async function copyText(text: Promise<string>): Promise<void> {
  if (typeof ClipboardItem === "undefined") return navigator.clipboard.writeText(await text);
  await navigator.clipboard.write([new ClipboardItem({ "text/plain": text.then((t) => new Blob([t], { type: "text/plain" })) })]);
}
