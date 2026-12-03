/**
 * 明暗的存储键与首帧脚本 —— ⚠️ 单独一个【非客户端】模块: 根布局 (服务端组件) 要拿到的是字符串本身,
 * 从带 "use client" 的模块导入, 拿到的是客户端引用而不是字符串。
 */
export const THEME_KEY = "geass-theme";

/**
 * 首帧之前执行 (layout 的内联脚本)。
 * ⭐ 没选过 = 深色 (默认); 选过「跟随系统」存的是 auto, 不写 data-theme, 交给 prefers-color-scheme。
 * ⚠️ 读不到本机存储 (隐私模式) 时也按默认深色。
 */
export const THEME_BOOT_SCRIPT = `(function(){var t=null;try{t=localStorage.getItem("${THEME_KEY}")}catch(e){}if(t==="auto")return;document.documentElement.setAttribute("data-theme",t==="light"?"light":"dark")})()`;
