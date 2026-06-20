/**
 * ========================================
 * Threed (3D CG) API (geass-go BFF)
 * ========================================
 * 对外稳定入口 (@/api/threed), 底层调 orval 生成函数 (src/api/generated/threed)。
 *
 * 端点 (全 POST + JSON body, 每端点一职责):
 *   listThreed / rankThreed / listThreedByTags / searchThreed /
 *   getThreedDetail / incrementThreedView。
 *
 * 资源特性: 多集型 (detail.episodes 含后端拼好的分集 URL 列表), 元数据全可选。
 * 成人内容: 需 role>=2 (网关门禁)。
 */
export {
  listThreed,
  rankThreed,
  listThreedByTags,
  searchThreed,
  getThreedDetail,
  incrementThreedView,
} from "@/api/generated/threed/threed";

export type { Threed, ThreedDetail, ThreedEpisode, ThreedPage } from "@/api/generated/model";
