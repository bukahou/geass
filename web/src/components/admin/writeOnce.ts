/**
 * 后台的写操作怎么发: 同一时间只发一次 (连点只算一次), 成了就让各处重取, 没成把原因交给页面显示。
 * ⭐ 后端拒绝 (这个账号不能改、已经不在了) 时也重取: 看到的多半已经旧了。
 */
import { create } from "zustand";
import { needsReauth } from "@/api/core/error";
import { bumpAdminVersion } from "./adminVersion";
import { isRefusal, orRefusal } from "./refusal";

/** 正在写的是哪一件; null = 没有 */
export const useWriting = create<{ what: string | null }>()(() => ({ what: null }));

export type WriteResult<T> = { done: T } | { failure: string } | null;

const TRY_AGAIN = "没有成功，请再试一次";

/** what = 写的是哪一件 (按钮据此显示忙)。null = 上一次还没完, 这一次没发。要先再认证一次的抛出, 包在 useReauth 的 guard 里用 */
export async function writeOnce<T>(what: string, request: () => Promise<T>): Promise<WriteResult<T>> {
  if (useWriting.getState().what !== null) return null;
  useWriting.setState({ what });
  try {
    const result = await orRefusal(request().then((done) => ({ done })));
    bumpAdminVersion();
    return isRefusal(result) ? { failure: result.message } : result;
  } catch (error) {
    if (needsReauth(error)) throw error;
    return { failure: TRY_AGAIN };
  } finally {
    useWriting.setState({ what: null });
  }
}

export const isFailure = <T>(result: WriteResult<T>): result is { failure: string } => result !== null && "failure" in result;
