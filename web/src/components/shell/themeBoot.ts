/**
 * 明暗的存储键与首帧脚本 —— ⚠️ 单独一个【非客户端】模块: 根布局 (服务端组件) 要拿到的是字符串本身,
 * 从带 "use client" 的模块导入, 拿到的是客户端引用而不是字符串。
 */
export const THEME_KEY = "geass-theme";

/** 首帧之前执行 (layout 的内联脚本): 只认 light / dark 两个值, 其余一律当跟随系统 */
export const THEME_BOOT_SCRIPT = `try{var t=localStorage.getItem("${THEME_KEY}");if(t==="light"||t==="dark")document.documentElement.setAttribute("data-theme",t)}catch(e){}`;
