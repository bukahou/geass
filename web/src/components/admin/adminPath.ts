/**
 * 后台的地址 —— 筛选、排序、页码、开着哪一部作品都写在地址里: 刷新、后退、收藏都不丢。
 * ⭐ 作品页、画质页的查询参数与接口的参数同名, 从地址里原样取出来交给后端: 认不认得、合不合法由后端判断, 这里不另写一份规则。
 */
import type { ListAdminAccountsParams, ListAdminLoginsParams, ListAdminOperationsParams, ListAdminQualityParams, ListAdminWorksParams, MediaType } from "@/api/v2/generated/model";

export const WORKS_PATH = "/admin/works";
export const QUALITY_PATH = "/admin/quality";
export const USERS_PATH = "/admin/users";
export const LOGINS_PATH = "/admin/logins";
export const OPS_PATH = "/admin/ops";

/** 作品页的筛选条件, 即接口的全部参数 */
const WORKS_PARAMS = ["scope", "type", "missing", "watched", "tag", "q", "sort", "page"] as const satisfies readonly (keyof ListAdminWorksParams)[];

export type WorksQuery = Partial<Record<(typeof WORKS_PARAMS)[number], string>>;

/** 画质页的筛选条件, 即接口的全部参数 */
const QUALITY_PARAMS = ["type", "state", "low", "line", "sort", "page"] as const satisfies readonly (keyof ListAdminQualityParams)[];

export type QualityQuery = Partial<Record<(typeof QUALITY_PARAMS)[number], string>>;

const USERS_PARAMS = ["filter", "page"] as const satisfies readonly (keyof ListAdminAccountsParams)[];
export type UsersQuery = Partial<Record<(typeof USERS_PARAMS)[number], string>>;

const LOGINS_PARAMS = ["result", "user", "page"] as const satisfies readonly (keyof ListAdminLoginsParams)[];
export type LoginsQuery = Partial<Record<(typeof LOGINS_PARAMS)[number], string>>;

/** 运维页的操作记录怎么筛 */
const OPS_PARAMS = ["kind", "page"] as const satisfies readonly (keyof ListAdminOperationsParams)[];
export type OpsQuery = Partial<Record<(typeof OPS_PARAMS)[number], string>>;

const withQuery = (path: string, params: URLSearchParams) => (params.size > 0 ? `${path}?${params}` : path);

type Values<K extends string> = { [P in K]?: string | number };

/** 带条件的地址; 没给的、空的不写 */
function hrefWith<K extends string>(path: string, keys: readonly K[], query: Values<K>): string {
  const params = new URLSearchParams();
  for (const key of keys) {
    const value = query[key];
    if (value !== undefined && value !== "") params.set(key, String(value));
  }
  return withQuery(path, params);
}

/** 从地址里取条件; 空的当没写, 不认识的键忽略 */
function queryIn<K extends string>(keys: readonly K[], params: URLSearchParams): Partial<Record<K, string>> {
  const out: Partial<Record<K, string>> = {};
  for (const key of keys) {
    const value = params.get(key);
    if (value) out[key] = value;
  }
  return out;
}

export const worksHref = (query: Values<keyof WorksQuery>) => hrefWith(WORKS_PATH, WORKS_PARAMS, query);
export const worksQuery = (params: URLSearchParams): WorksQuery => queryIn(WORKS_PARAMS, params);
export const qualityHref = (query: Values<keyof QualityQuery>) => hrefWith(QUALITY_PATH, QUALITY_PARAMS, query);
export const qualityQuery = (params: URLSearchParams): QualityQuery => queryIn(QUALITY_PARAMS, params);
export const usersHref = (query: Values<keyof UsersQuery>) => hrefWith(USERS_PATH, USERS_PARAMS, query);
/** 用户页, 打开就是「新建账号」的小窗 (从第三方那边认证回来时用) */
export const NEW_ACCOUNT_PARAM = "new";
export const newAccountHref = `${USERS_PATH}?${NEW_ACCOUNT_PARAM}=1`;
export const usersQuery = (params: URLSearchParams): UsersQuery => queryIn(USERS_PARAMS, params);
export const loginsHref = (query: Values<keyof LoginsQuery>) => hrefWith(LOGINS_PATH, LOGINS_PARAMS, query);
export const loginsQuery = (params: URLSearchParams): LoginsQuery => queryIn(LOGINS_PARAMS, params);
export const opsHref = (query: Values<keyof OpsQuery>) => hrefWith(OPS_PATH, OPS_PARAMS, query);
export const opsQuery = (params: URLSearchParams): OpsQuery => queryIn(OPS_PARAMS, params);

/** 「类型:编号」—— 地址里的 open、以及列表里那个链接的记号 (关上侧板后焦点回到它) */
export const workKey = (mediaType: MediaType, mediaId: number) => `${mediaType}:${mediaId}`;

/** 「user:编号」—— 打开的是一个账号 */
export const userKey = (userId: string) => `user:${userId}`;

/** 用户页上直接开着这个人的侧板 */
export const userHref = (userId: string) => openHref(USERS_PATH, new URLSearchParams(), userKey(userId));

/** 侧板里在做什么: one = 改这一部, queue = 逐个补这一批; 没有 = 只看 */
export type EditMode = "one" | "queue";

/** 在当前页上打开一部作品 (key = workKey) 或一个账号 (key = userKey) 的侧板, 其他条件不动; 给了 edit 就直接进编辑 */
export function openHref(pathname: string, params: URLSearchParams, key: string, edit?: EditMode): string {
  const next = new URLSearchParams(params);
  next.set("open", key);
  if (edit) next.set("edit", edit);
  else next.delete("edit");
  return withQuery(pathname, next);
}

export function closeHref(pathname: string, params: URLSearchParams): string {
  const next = new URLSearchParams(params);
  next.delete("open");
  next.delete("edit");
  return withQuery(pathname, next);
}

/** 地址里的 edit; 不认识的当成只看 */
export function parseEdit(value: string | null): EditMode | null {
  return value === "one" || value === "queue" ? value : null;
}

/** 作品页上开着批量改的侧板 (选了哪些不在地址里: 刷新就没了) */
export const BULK_PARAM = "bulk";

export function bulkHref(params: URLSearchParams, open: boolean): string {
  const next = new URLSearchParams(params);
  if (open) next.set(BULK_PARAM, "1");
  else next.delete(BULK_PARAM);
  return withQuery(WORKS_PATH, next);
}

const UUID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;

/** 地址里的 open 是一个账号时, 它的编号; 不是账号 (或编号写错) → null */
export function parseOpenUser(value: string | null): string | null {
  const id = value?.startsWith("user:") ? value.slice("user:".length) : "";
  return UUID.test(id) ? id : null;
}

/** 地址里的 open 是一部作品时: 没写 → null; 写法不对 → "invalid" (要告诉人, 不当成没写)。类型认不认得由后端判断。 */
export function parseOpen(value: string | null): { mediaType: MediaType; mediaId: number } | "invalid" | null {
  if (value === null) return null;
  const m = /^([a-z]+):([1-9]\d*)$/.exec(value);
  const mediaId = Number(m?.[2]);
  if (!m || !Number.isSafeInteger(mediaId)) return "invalid";
  return { mediaType: m[1] as MediaType, mediaId };
}
