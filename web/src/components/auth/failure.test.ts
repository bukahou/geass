import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { AxiosError, CanceledError } from "axios";
import { createTranslator } from "next-intl";
import { describe, expect, it } from "vitest";
import ja from "../../../messages/ja.json";
import zh from "../../../messages/zh.json";
import { ApiError, apiErrorOf } from "@/api/core/error";
import type { PasswordProblem } from "@/api/v2/generated/model";
import { PASSWORD_PROBLEMS, REASONS, emptyField, explainFailure, waitLine, type AccountFailure, type AccountFlow } from "./failure";

const FLOWS: AccountFlow[] = ["signIn", "register", "recovery", "setup", "changePassword", "changeEmail", "reauth", "createAccount"];
const HAN_ONLY = "后端的中文说明";

const refused = (reason?: string, extra: { status?: number; problems?: PasswordProblem[]; wait?: number } = {}) =>
  new ApiError({ code: "x", message: HAN_ONLY, reason, problems: extra.problems }, extra.status ?? 400, extra.wait);

/** 页面上真正显示的话 (缺键、缺参数时翻译器会报错) */
function say(locale: "zh" | "ja", failure: AccountFailure): string[] {
  const t = createTranslator({
    locale,
    messages: { zh, ja }[locale],
    namespace: "auth",
    onError: (error) => {
      throw error;
    },
  }) as unknown as (key: string, values?: Record<string, number>) => string;
  return failure.lines.map((line) => t(line.key, line.values));
}

// ⭐ 契约里写着哪些码, 就得每个都有说法: 从契约原文里取, 不在这里另抄一份
const contract = readFileSync(fileURLToPath(new URL("../../../../api/openapi/gateway.yaml", import.meta.url)), "utf8");
const listed = (text: string) => text.split("/").map((word) => word.trim());
const contractReasons = [...new Set([...contract.matchAll(/reason = ([a-z_]+(?: \/ [a-z_]+)*)/g)].flatMap((m) => listed(m[1])))];
const contractProblems = listed(/PasswordProblem:[\s\S]*?>-\s+([a-z_]+(?: \/ [a-z_]+)+);/.exec(contract)?.[1] ?? "");

describe("没成功时怎么说", () => {
  it("契约里取得到码 (取的办法没坏)", () => {
    expect(contractReasons).toEqual(expect.arrayContaining(["invalid_credentials", "throttled", "username_taken", "email_taken", "password_rejected"]));
    expect(contractProblems).toEqual(expect.arrayContaining(["too_short", "breached"]));
  });

  it("契约里的每个原因码都定了怎么说", () => {
    expect(contractReasons.filter((reason) => !Object.hasOwn(REASONS, reason))).toEqual([]);
    expect(contractProblems.filter((problem) => !Object.hasOwn(PASSWORD_PROBLEMS, problem))).toEqual([]);
  });

  it.each(["zh", "ja"] as const)("%s: 每个码在每件事上都有话说, 不是键名, 也不是后端的原文", (locale) => {
    for (const flow of FLOWS)
      for (const reason of Object.keys(REASONS)) {
        const lines = say(locale, explainFailure(refused(reason, { wait: 300 }), flow));
        expect(lines.length, reason).toBeGreaterThan(0);
        for (const line of lines) {
          expect(line, reason).not.toMatch(/failures\.|passwordProblems\.|undefined|NaN/);
          expect(line, reason).not.toContain(HAN_ONLY);
        }
      }
  });

  it("说在哪一格下面", () => {
    const fieldOf = (reason: string, flow: AccountFlow = "register") => explainFailure(refused(reason), flow).field;
    expect([fieldOf("username_taken"), fieldOf("invalid_username")]).toEqual(["username", "username"]);
    expect([fieldOf("email_taken"), fieldOf("invalid_email")]).toEqual(["email", "email"]);
    expect([fieldOf("invalid_code"), fieldOf("password_rejected")]).toEqual(["code", "password"]);
    for (const reason of ["invalid_credentials", "throttled", "account_disabled", "delivery_unavailable"]) expect(fieldOf(reason, "signIn"), reason).toBeUndefined();
    expect([fieldOf("invalid_code", "changePassword"), fieldOf("password_rejected", "changePassword"), fieldOf("invalid_credentials", "reauth")]).toEqual(["code", "password", "password"]);
    // 分不出是登录名还是设定码不对
    expect(fieldOf("invalid_code", "setup")).toBeUndefined();
  });

  it("同一个码在不同的事上说法不同", () => {
    const zhOf = (reason: string, flow: AccountFlow) => say("zh", explainFailure(refused(reason), flow))[0];
    expect(zhOf("method_not_allowed", "register")).toBe("现在不开放注册");
    expect(zhOf("method_not_allowed", "recovery")).toBe("这个账号不能这样做");
    expect(zhOf("invalid_code", "setup")).toContain("设定码");
    expect(zhOf("invalid_code", "register")).toBe("验证码不对或过期了");
  });

  it("密码的问题逐条说, 数字取自回答; 没给数字、没见过的换成通用的一句", () => {
    const failure = explainFailure(
      refused("password_rejected", { problems: [{ problem: "too_short", params: { min: 9 } }, { problem: "common" }, { problem: "too_long" }, { problem: "toString" }, { problem: "made_up" }] }),
      "register",
    );
    expect(failure.field).toBe("password");
    expect(say("zh", failure)).toEqual(["太短了，至少 9 位", "这个密码太常见了，换一个", "这个密码不能用，换一个", "这个密码不能用，换一个", "这个密码不能用，换一个"]);
    expect(say("ja", failure)[0]).toBe("短すぎます。9 文字以上にしてください");
    expect(explainFailure(refused("password_rejected"), "setup")).toMatchObject({ field: "password", lines: [{ key: "passwordProblems.unknown" }] });
    for (const problem of Object.keys(PASSWORD_PROBLEMS)) {
      const spoken = explainFailure(refused("password_rejected", { problems: [{ problem, params: { min: 8, max: 128, count: 3 } }] }), "register");
      expect(spoken.lines[0].key, problem).toBe(`passwordProblems.${problem}`);
      for (const locale of ["zh", "ja"] as const) expect(say(locale, spoken)[0]).not.toContain("passwordProblems");
    }
  });

  it("要等多久: 按 Retry-After 往上取整, 一小时以上说小时", () => {
    const zhOf = (seconds?: number) => say("zh", explainFailure(refused("throttled", { status: 429, wait: seconds }), "signIn"))[0];
    expect(zhOf(300)).toBe("试得太多了，过 5 分钟再试");
    expect(zhOf(1)).toBe("试得太多了，过 1 分钟再试");
    expect(zhOf(241)).toBe("试得太多了，过 5 分钟再试");
    expect(zhOf(86_000)).toBe("试得太多了，过 24 小时再试");
    expect(zhOf()).toBe("试得太多了，稍后再试");
    expect(waitLine(3540)).toEqual({ key: "failures.throttledMinutes", values: { minutes: 59 } });
    expect(waitLine(3541)).toEqual({ key: "failures.throttledHours", values: { hours: 1 } });
  });

  it("没见过的码、没有码的 (含服务端故障)、断网、别的错误: 通用的一句, 不带后端的原文", () => {
    const zhOf = (error: unknown) => say("zh", explainFailure(error, "signIn"))[0];
    for (const error of [refused("brand_new_reason"), refused("constructor"), refused(undefined, { status: 500 }), refused("lookup_unavailable", { status: 503 }), new Error("x"), undefined]) expect(zhOf(error)).toBe("没成功，稍后再试一次");
    expect(zhOf(new AxiosError("Network Error", "ERR_NETWORK"))).toBe("没连上，检查一下网络再试");
    expect(zhOf(new CanceledError())).toBe("没成功，稍后再试一次");
    // 发不了信是另一回事: 5xx 也照说
    expect(zhOf(refused("delivery_unavailable", { status: 503 }))).toBe("现在发不出信，稍后再试");
  });

  it("漏填的说在那一格下面", () => {
    expect(emptyField("email")).toEqual({ field: "email", lines: [{ key: "failures.empty" }] });
  });
});

describe("错误回答 → ApiError", () => {
  it("带上原因码、逐条说明与 Retry-After", () => {
    const error = apiErrorOf({ status: 429, headers: { "retry-after": "42" }, data: { code: "too_many_requests", message: "m", reason: "throttled" } });
    expect(error).toMatchObject({ status: 429, retryAfterSeconds: 42, body: { reason: "throttled" } });
    expect(apiErrorOf({ status: 429, headers: {}, data: { code: "c", message: "m" } })?.retryAfterSeconds).toBeUndefined();
    expect(apiErrorOf({ status: 429, headers: { "retry-after": "Wed, 21 Oct 2026 07:28:00 GMT" }, data: { code: "c", message: "m" } })?.retryAfterSeconds).toBeUndefined();
  });
  it("不是那个形状的不冒充", () => {
    expect(apiErrorOf({ status: 502, headers: {}, data: "<html>" })).toBeNull();
    expect(apiErrorOf(undefined)).toBeNull();
  });
});
