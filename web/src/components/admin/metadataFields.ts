/** 资料项的叫法: 总览的「没有标签」、作品页的「缺标签、简介」与筛选项共用 */
import type { AdminMetadataField } from "@/api/v2/generated/model";

export const FIELD_NAME: Record<AdminMetadataField, string> = { tags: "标签", description: "简介", releaseDate: "发行日期", cover: "封面" };

/** 「缺标签、简介」; 都填了是 null */
export const missingText = (missing: AdminMetadataField[]) => (missing.length > 0 ? `缺${missing.map((f) => FIELD_NAME[f]).join("、")}` : null);
