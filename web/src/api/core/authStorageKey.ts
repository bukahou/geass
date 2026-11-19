/**
 * 登录态在 localStorage 里的键 —— zustand persist (authStore) 写它, 请求拦截器 (request.ts) 直接读写它。
 * ⭐ 只在这里定义一次: 两处各写一份字面量的话, 改一边另一边就读不到登录态, 而且不报错。
 * ⚠️ 本模块不 import 任何东西 —— request.ts 与 authStore.ts 互相依赖, 键放在任一方都会成环。
 */
export const AUTH_STORAGE_KEY = "geass-auth";
