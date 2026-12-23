/** 保存资料的结果: 存上了 / 被别人改过 / 没存上。后两种草稿都留着。 */
import { ApiError } from "@/api/core/error";
import type { AdminEditConflict, AdminFieldConflict, AdminSaveResult } from "@/api/v2/generated/model";
import { formatCount } from "../format";
import { isRefusal, orRefusal } from "../refusal";

export type SaveOutcome =
  | { kind: "saved"; result: AdminSaveResult }
  | { kind: "conflict"; message: string; conflicts: AdminFieldConflict[] }
  | { kind: "failed"; message: string };

const EDIT_CONFLICT = "edit_conflict";

export async function saveOutcome(request: Promise<AdminSaveResult>): Promise<SaveOutcome> {
  try {
    const result = await orRefusal(request);
    return isRefusal(result) ? { kind: "failed", message: result.message } : { kind: "saved", result };
  } catch (e) {
    if (e instanceof ApiError && e.code === EDIT_CONFLICT) return { kind: "conflict", message: e.message, conflicts: (e.body as AdminEditConflict).conflicts ?? [] };
    return { kind: "failed", message: "没有存上，请再试一次" };
  }
}

const untilText = (seconds: number) => (seconds < 3600 ? `${Math.ceil(seconds / 60)} 分钟` : `${Math.ceil(seconds / 3600)} 小时`);

/** total: 批量时一共选了几部 */
export function savedText({ changed, unchanged, staleSeconds }: AdminSaveResult, total?: number): string {
  if (changed === 0) return "内容没有变化";
  const what = total === undefined ? "已保存" : `${formatCount(changed)} 部已保存${unchanged > 0 ? `，${formatCount(unchanged)} 部本来就是这样` : ""}`;
  return `${what}，${staleSeconds ? `主站的筛选选项最多 ${untilText(staleSeconds)}后更新` : "主站刷新就能看到"}`;
}
