/**
 * 写首帧标记 (见 bootMarks) 的内联脚本 —— 单独一个模块: 只有根布局 (服务端组件) 要它, 不进浏览器的包。
 *
 * ⚠️ 登录态的键与字段来自 authStore 的持久化 (authStorageKey), 只读不写。登录已过期的人会多看一会儿占位, 接手后照常换成访客版。
 */
import { AUTH_STORAGE_KEY } from "@/api/core/authStorageKey";
import { NOTHING_TO_CONTINUE, NOTHING_TO_CONTINUE_KEY } from "./bootMarks";

/** 脚本一直没能接手 (下载失败) 时, 图片最多藏这么久 */
const BOOTING_LIMIT_MS = 6000;

export const BOOT_MARKS_SCRIPT = `(function(){var d=document.documentElement;d.setAttribute("data-booting","");setTimeout(function(){d.removeAttribute("data-booting")},${BOOTING_LIMIT_MS});try{var s=JSON.parse(localStorage.getItem("${AUTH_STORAGE_KEY}"));if(!s||!s.state||!s.state.isAuthenticated)return;d.setAttribute("data-member",localStorage.getItem("${NOTHING_TO_CONTINUE_KEY}")?"${NOTHING_TO_CONTINUE}":"")}catch(e){}})()`;
