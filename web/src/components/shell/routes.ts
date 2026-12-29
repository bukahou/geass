/**
 * 全站的导航结构与地址 —— ⭐ 唯一一份, 左边栏 / 头像菜单 / 「我的」页签 / 作品链接都从这里取。
 *
 * # 主导航按【内容类型】切
 *   动画 / 电影 / 剧集 / 音乐 (+ 有权限时的私密)。访客打开就是内容; 个人的东西 (历史 / 在追 / 收藏 /
 *   片单 / 日记) 登录后才出现 (左边栏「我的」一组、窄屏的头像菜单)。
 *
 * # 地址按领域分前缀
 *   /video/{type}/{id}   /music/album/{id}   /private/{type}/{id}
 * ⭐ 网址本身就说明了它属于哪个领域; 私密内容全部落在 /private/* 下, 整棵 /private 要求认证与权限。
 */
import type { ContentDomain, MediaType } from "@/api/v2/generated/model";
import { AuthType } from "@/api/v2/generated/model/authType";
import { PermissionKey } from "@/api/v2/generated/model/permissionKey";
import { privateDomain } from "@/components/browse/domains";
import { signInPageHref } from "./signInPages";

export const PERM_ADULT = PermissionKey.ContentAdult;
/** 后台 (含授权与封禁) */
export const PERM_USER_MANAGE = PermissionKey.UserManage;

/** 后台 (/admin/*) */
export const isAdminPath = (pathname: string): boolean => pathname === "/admin" || pathname.startsWith("/admin/");

/**
 * 「我的」各页签 / 头像菜单里的个人入口 —— ⭐ 唯一一份, 两处都从这里取 (按账号筛过的见 useMeLinks)。
 * ⭐ 先是作品 (观看历史 / 在追 / 收藏 / 片单 / 日记), 再是账号 (个人信息 / 账号与安全 / 登录设备)。
 * ⭐ /me 本身落到观看历史 (见 app/me/page.tsx)。
 * ⭐ 头像菜单: 宽屏只放账号一组 (作品一组在左边栏); 窄屏没有左边栏, 两组都放。
 */
export interface MeLink {
  key: "history" | "follows" | "favorites" | "collections" | "diary" | "profile" | "security" | "sessions";
  href: string;
  /** 分组: 作品 / 账号 */
  group: "works" | "account";
}

export const ME_LINKS: MeLink[] = [
  { key: "history", href: "/me/history", group: "works" },
  { key: "follows", href: "/me/follows", group: "works" },
  { key: "favorites", href: "/me/favorites", group: "works" },
  { key: "collections", href: "/me/collections", group: "works" },
  { key: "diary", href: "/me/diary", group: "works" },
  { key: "profile", href: "/me/profile", group: "account" },
  { key: "security", href: "/me/security", group: "account" },
  { key: "sessions", href: "/me/sessions", group: "account" },
];

/**
 * 这种账号看得到哪些「我的」入口。⭐ 「账号与安全」只给本站账号: 第三方账号的密码与邮箱都在那边, 这里没有可改的。
 * ⭐ 还不知道是哪一种 (存着的登录是以前的, 资料还没取回来) 时先不出现。
 */
export const meLinksFor = (authType: AuthType | undefined): MeLink[] => (authType === AuthType.password ? ME_LINKS : ME_LINKS.filter((l) => l.key !== "security"));

/** 账号与安全, 打开就展开改密码的表单 */
export const CHANGE_PASSWORD_HREF = "/me/security?open=password";

/**
 * 某类作品属于哪个领域 —— ⭐ 直接取自领域配置 (browse/domains.ts), 前端只此一份类型清单。
 * ⚠️ 后端另有一份登记 (internal/mediatype), 那一份决定门禁; 这里只决定地址与放在哪个空间。
 *   契约加了新类型时, browse/domains.test.ts 会失败, 直到这里也定下它的去处。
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
 * ⭐ label 带上维度名 (同一 field 在不同类型下叫法不同), 视频的结果页标题直接用 (私密的维度页按 facetName 自己取)。
 * ⭐ name = 值的显示名: 题材组合的 value 是 id 串 ("1,5"), 页面标题要写题材名。
 */
export function facetHref(mediaType: MediaType, field: string, value: string, label?: string, name?: string): string {
  const base = PRIVATE_TYPES.includes(mediaType) ? "/private/by" : "/video/by";
  const q = new URLSearchParams({ type: mediaType, field, value });
  if (label) q.set("label", label);
  if (name) q.set("name", name);
  return `${base}?${q}`;
}

/**
 * 搜索去哪一页 —— 公开检索与私密检索分开 (用户 2026-10-11 裁定)。
 * ⭐ 在私密区里搜 = 私密搜索 (/private/search, 套着私密区的权限与隐私遮罩); 其余地方 = 公开搜索。
 *   ⛔ 公开搜索页上永远不会出现私密结果 (后端按 domain 分, 见契约 /api/v2/search)。
 */
export function searchPageHref(domain: ContentDomain, q: string, type?: string): string {
  const p = new URLSearchParams({ q });
  if (type) p.set("type", type);
  return `${domain === "private" ? "/private/search" : "/search"}?${p}`;
}

/**
 * 要登录才能进的页面 (免登录浏览, 用户 2026-10-11 裁定): 「我的」、私密区、后台。
 * ⭐ 今天一部 (/today) 2026-10-11 起访客也能看: 接口搬到 /browse/today (可选登录), 访客按日期挑。
 * ⭐ 其余页面访客可看 —— 网关对浏览类接口是【可选登录】, 访客只拿到公开内容。
 * ⚠️ 这是【渲染上的】门, 不是安全边界: 真正的门禁在网关。
 */
export function requiresLogin(pathname: string): boolean {
  return isAdminPath(pathname) || ["/me", "/private"].some((p) => pathname === p || pathname.startsWith(`${p}/`));
}

/** 登录页地址, 带上原路径 (可以带查询参数) —— 登录完回到这里而不是首页 */
export function loginHref(path: string): string {
  return signInPageHref("login", path);
}
