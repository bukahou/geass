/**
 * ========================================
 * Utils Exports
 * ========================================
 *
 * mediaUrlBuilder 已于 2026-08-24 删除 —— 它是 Java 旧版遗留的前端 URL 拼接,
 * base 是相对路径 "/media", 在 CF Pages 静态部署下解析到站点自身而非 CDN。
 * 媒体 URL 的唯一来源是后端 (CLAUDE.md #11), 前端不再有第二套拼接实现。
 */

export * from "./media-url";
export * from "./mediaAdapter";
