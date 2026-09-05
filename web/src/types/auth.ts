/**
 * ========================================
 * Auth Types
 * ========================================
 */

export interface User {
  /** UUID 字符串形式 (后端存 BINARY(16), 传输用字符串) */
  userID: string;
  username: string;
  name: string;
  avatar?: string;
  email?: string;
  emailVerified?: boolean;
  /**
   * 权限集。
   *
   * ⭐ 空数组是【正常状态】—— 普通注册用户就没有任何权限。
   * 注册买到的是身份(一个存收藏/历史的位置), 不是权力。
   * ⛔ 不得把空数组解释成"还没加载"或"出错了"。
   *
   * ⚠️ 前端的权限判断只用于【渲染】(显不显示某个入口),
   * ⛔ 不是门禁 —— 真正能不能进由网关说了算。
   */
  permissions: string[];
  registrationDate?: string;
}

/** 权限值 —— 与后端 internal/user/model 的常量一致。 */
export const PERM_CONTENT_ADULT = "content:adult";
export const PERM_CONTENT_MANAGE = "content:manage";
export const PERM_USER_MANAGE = "user:manage";
export const PERM_ALL = "*";

export interface LoginRequest {
  username: string;
  password: string;
}

export interface LoginResponse {
  token: string;
  user: User;
}

export interface RegisterRequest {
  username: string;
  password: string;
  nickname?: string;
}
