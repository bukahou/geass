import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/api/core/error";
import { setAdminQualityMarks } from "@/api/v2/generated/admin/admin";
import { useToastStore } from "@/store/toastStore";
import { adminVersion } from "../adminVersion";
import { useQualityMarks } from "./qualityMarks";

vi.mock("@/api/v2/generated/admin/admin", () => ({ setAdminQualityMarks: vi.fn() }));
const send = vi.mocked(setAdminQualityMarks);
const said = () => useToastStore.getState().message;
const work = { mediaType: "av", mediaId: 1, title: "不该发出去的标题" } as const;

describe("标画质", () => {
  beforeEach(() => {
    send.mockReset();
    useQualityMarks.setState({ busy: false });
  });

  it("标上了: 只发类型和编号, 别处重取, 说一声", async () => {
    send.mockResolvedValue({ changed: 1, unchanged: 0 });
    const before = adminVersion();
    expect(await useQualityMarks.getState().mark("replace", [work])).toBeNull();
    expect(send).toHaveBeenCalledWith({ mark: "replace", works: [{ mediaType: "av", mediaId: 1 }] });
    expect(adminVersion()).toBe(before + 1);
    expect(useQualityMarks.getState().busy).toBe(false);
    expect(said()).toBe("已收进换源清单");
    await useQualityMarks.getState().mark("accepted", [work, { mediaType: "av", mediaId: 2 }]);
    expect(said()).toBe("2 部已标为就这样");
  });

  it("没标上: 把后端说的原因交回来, 不重取, 不能说成标好了", async () => {
    const before = adminVersion();
    send.mockRejectedValue(new ApiError({ code: "failed_precondition", message: "没有保存: 账号没有写权限" }));
    expect(await useQualityMarks.getState().mark("replace", [work])).toBe("没有保存: 账号没有写权限");
    expect(said()).toBe("没有保存: 账号没有写权限");
    send.mockRejectedValue(new Error("断网"));
    expect(await useQualityMarks.getState().mark("replace", [work])).toBe("没有标上，请再试一次");
    expect(adminVersion()).toBe(before);
    expect(useQualityMarks.getState().busy).toBe(false);
  });

  it("上一次还没回来时不再发: 连点两下只发一次", async () => {
    let finish: (result: { changed: number; unchanged: number }) => void = () => {};
    send.mockReturnValue(new Promise((ok) => (finish = ok)));
    const first = useQualityMarks.getState().mark("replace", [work]);
    expect(await useQualityMarks.getState().mark("accepted", [work])).not.toBeNull();
    finish({ changed: 1, unchanged: 0 });
    expect(await first).toBeNull();
    expect(send).toHaveBeenCalledTimes(1);
  });
});
