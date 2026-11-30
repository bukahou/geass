/**
 * 全站的导航结构与地址 —— ⭐ 唯一一份, 顶栏 / 头像菜单 / 作品链接都从这里取。
 *
 * # 顶层按【内容类型】切 (2026-11 重新设计)
 *   动漫 / 电影 / 剧集 / 音乐 (+ 有权限时的私密)。访客打开就是内容; 个人的东西 (历史 / 收藏 / 在追 /
 *   片单 / 日记) 收在头像菜单里, ⛔ 不进主导航 (用户 2026-11-30: 网页先打开的是没有个人信息的状态)。
 *
 * # 地址按领域分前缀
 *   /video/{type}/{id}   /music/album/{id}   /private/{type}/{id}
 * ⭐ 网址本身就说明了它属于哪个领域; 私密内容全部落在 /private/* 下, 整棵 /private 要求认证与权限。
 */
import type { MediaType } from "@/api/v2/generated/model";
import { privateDomain } from "@/components/browse/domains";

export const PERM_ADULT = "content:adult";

/**
 * 「我的」各页签 / 头像菜单里的个人入口 —— ⭐ 唯一一份, 两处都从这里取。
 * ⭐ 先是作品 (历史 / 追番 / 收藏 / 片单 / 日记), 再是账号 (设备 / 个人信息 / 人员管理): 「我的」也以内容为主。
 * ⭐ /me 本身落到历史 (见 app/me/page.tsx)。
 * ⭐ 人员管理只放基础的、与 iOS 看齐 (用户 2026-10-10 裁定), 只对持 user:manage 的账号出现 (渲染判断, 门禁在网关)。
 */
export interface MeLink {
  key: "history" | "follows" | "favorites" | "collections" | "diary" | "sessions" | "profile" | "users";
  href: string;
  requires?: string;
  /** 菜单里分组: 作品 / 账号 */
  group: "works" | "account";
}

export const ME_LINKS: MeLink[] = [
  { key: "history", href: "/me/history", group: "works" },
  { key: "follows", href: "/me/follows", group: "works" },
  { key: "favorites", href: "/me/favorites", group: "works" },
  { key: "collections", href: "/me/collections", group: "works" },
  { key: "diary", href: "/me/diary", group: "works" },
  { key: "sessions", href: "/me/sessions", group: "account" },
  { key: "profile", href: "/me/profile", group: "account" },
  { key: "users", href: "/me/users", requires: "user:manage", group: "account" },
];

/**
 * 某类作品属于哪个领域 —— ⭐ 直接取自领域配置 (browse/domains.ts), 前端只此一份类型清单。
 * ⚠️ 后端的成人类型表 (网关 adult.go / ConfigMap) 仍是另外两份: 规范检查已记录, 用户决定暂不处理。
 *   根治是让后端在卡片上下发"属于哪个领域", 前端只读字段。
 */
const PRIVATE_TYPES: MediaType[] = privateDomain.types.map((t) => t.mediaType);

/**
 * 作品的地址 —— 全站只有一种"打开作品", 差别只在要不要直接播。
 */
export function workHref(mediaType: MediaType, mediaId: number, opts?: { play?: boolean }): string {
  const q = opts?.play ? "?play=1" : "";
  if (mediaType === "album") return `/music/album/${mediaId}${q}`;
  // ⚠️ 歌曲不是独立可寻址的资源 (它是专辑详情里的一首), 没有自己的页面
  if (mediaType === "song") return "/music";
  if (PRIVATE_TYPES.includes(mediaType)) return `/private/${mediaType}/${mediaId}${q}`;
  return `/video/${mediaType}/${mediaId}${q}`;
}

/**
 * 维度结果页的地址 —— 作品页上可点的「工作室 X」「导演 X」、相关推荐的「全部 ›」都用它。
 * ⭐ label 带上后端下发的维度名 (同一 field 在不同类型下叫法不同), 结果页标题直接用。
 */
export function facetHref(mediaType: MediaType, field: string, value: string, label?: string): string {
  const base = privateDomain.types.some((s) => s.mediaType === mediaType) ? "/private/by" : "/video/by";
  const q = new URLSearchParams({ type: mediaType, field, value });
  if (label) q.set("label", label);
  return `${base}?${q}`;
}

/**
 * 搜索去哪一页 —— 公开检索与私密检索分开 (用户 2026-10-11 裁定)。
 * ⭐ 在私密区里搜 = 私密搜索 (/private/search, 套着私密区的权限与隐私遮罩); 其余地方 = 公开搜索。
 *   ⛔ 公开搜索页上永远不会出现私密结果 (后端按 domain 分, 见契约 /api/v2/search)。
 */
/**
 * 要登录才能进的页面 (免登录浏览, 用户 2026-10-11 裁定): 「我的」、私密区。
 * ⭐ 今天一部 (/today) 2026-10-11 起访客也能看: 接口搬到 /browse/today (可选登录), 访客按日期挑。
 * ⭐ 其余页面访客可看 —— 网关对浏览类接口是【可选登录】, 访客只拿到公开内容。
 * ⚠️ 这是【渲染上的】门, 不是安全边界: 真正的门禁在网关。
 */
export function requiresLogin(pathname: string): boolean {
  return ["/me", "/private"].some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

/** 登录页地址, 带上原路径 —— 登录完回到这里而不是首页 */
export function loginHref(pathname: string): string {
  return pathname && pathname !== "/" ? `/login?next=${encodeURIComponent(pathname)}` : "/login";
}

export function searchPathFor(pathname: string): "/search" | "/private/search" {
  return pathname.startsWith("/private") ? "/private/search" : "/search";
}

/**
 * 「我的」入口 (历史 / 收藏 / 在追) 在当前区域里指向哪 —— 「我的」只放公开, 私密的在私密区 (2026-10-11 裁定)。
 * ⭐ 在私密区里点这三个入口 = 「我的私密」(/private/me/*); 其余地方 = 「我的」。片单 / 日记暂无私密版, 不变。
 */
export function meEntryHref(key: string, pathname: string): string {
  const privateVersion = ["history", "favorites", "follows"].includes(key) && pathname.startsWith("/private");
  return privateVersion ? `/private/me/${key}` : `/me/${key}`;
}
