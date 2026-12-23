/**
 * 首帧标记: 脚本接手之前, 样式要知道的两件事, 由布局里的内联脚本 (bootMarksScript) 写在 <html> 上, 接手之后由外壳摘掉。
 *
 *   data-member   这台机器上登录过。网页对每个人是同一份 (访客版), 登录态只在本机存储里: 不先标出来的话,
 *                 登录的人会先看到访客那一份再被换掉。⇒ 因人而异的位置先画占位。
 *   data-booting  脚本还没接手。网页里已经带着整页的图片地址, 一起下载会把脚本挤在后面、整页迟迟点不动。
 *                 ⇒ 除了主打位那一张, 其余的图等脚本接手再下载 (藏着的懒加载图不下载)。
 *
 * ⭐ 都只影响首帧怎么画; 接手之后登录与否一律看 authStore。没有脚本时两个标记都不会有, 图片照常全部显示。
 */

/** 上次打开首页时「接着看」是空的: 首帧不给它留位置, 免得留了又收、下面的内容往上跳 */
export const NOTHING_TO_CONTINUE_KEY = "geass-nothing-to-continue";
/** 这时 data-member 的值 (平时是空串) */
export const NOTHING_TO_CONTINUE = "nothing-to-continue";

/** 脚本接手了、登录态也读回了: 标记用完了 */
export function clearBootMarks() {
  delete document.documentElement.dataset.booting;
  delete document.documentElement.dataset.member;
}
