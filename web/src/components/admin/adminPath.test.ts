import { describe, expect, it } from "vitest";
import { bulkHref, closeHref, loginsHref, loginsQuery, openHref, opsHref, parseEdit, parseOpen, parseOpenUser, userHref, userKey, usersHref, qualityHref, qualityQuery, workKey, worksHref, worksQuery } from "./adminPath";

const at = (path: string) => new URLSearchParams(path.split("?")[1] ?? "");

describe("后台的地址", () => {
  it("作品页: 只写给了的条件, 特殊字符要编码", () => {
    expect(worksHref({})).toBe("/admin/works");
    expect(worksHref({ scope: "all", missing: "tags" })).toBe("/admin/works?scope=all&missing=tags");
    expect(worksHref({ type: "av", tag: 7, q: "", page: undefined })).toBe("/admin/works?type=av&tag=7");
    expect(at(worksHref({ scope: "all", q: "50% _ ' & #1" })).get("q")).toBe("50% _ ' & #1");
  });

  it("读地址: 原样取出已知的条件交给后端判断, 空的当没写, 不认识的键忽略", () => {
    const q = worksQuery(at("/admin/works?scope=nope&page=abc&q=&tag=7&open=av:1&utm=x"));
    expect(q).toEqual({ scope: "nope", page: "abc", tag: "7" });
  });

  it("画质页: 同样只写给了的; 认不出的取值原样交给后端", () => {
    expect(qualityHref({})).toBe("/admin/quality");
    expect(qualityHref({ type: "uraanime", state: "short", line: 3000, page: undefined })).toBe("/admin/quality?type=uraanime&state=short&line=3000");
    expect(qualityQuery(at("/admin/quality?state=todo&line=abc&low=&page=2&open=av:1&scope=all"))).toEqual({ state: "todo", line: "abc", page: "2" });
  });

  it("打开侧板: 留在当前页, 其他条件不动; 换一部只换 open; 关上回到原样", () => {
    const here = at("/admin/works?scope=all&q=a%26b&page=3");
    const opened = openHref("/admin/works", here, workKey("uraanime", 12));
    expect(at(opened).get("open")).toBe("uraanime:12");
    expect(at(opened).get("q")).toBe("a&b");
    expect(at(opened).get("page")).toBe("3");
    expect(at(openHref("/admin/works", at(opened), "av:5")).getAll("open")).toEqual(["av:5"]);
    expect(closeHref("/admin/works", at(opened))).toBe("/admin/works?scope=all&q=a%26b&page=3");
    expect(closeHref("/admin", at("/admin?open=av:1"))).toBe("/admin");
  });

  it("看还是改也在地址里: 换成只看或关上时一起去掉; 不认识的当成只看", () => {
    const here = at("/admin/works?missing=tags");
    const editing = openHref("/admin/works", here, "av:5", "queue");
    expect(editing).toBe("/admin/works?missing=tags&open=av%3A5&edit=queue");
    expect(at(openHref("/admin/works", at(editing), "av:5")).has("edit")).toBe(false);
    expect(closeHref("/admin/works", at(editing))).toBe("/admin/works?missing=tags");
    expect([parseEdit("one"), parseEdit("queue"), parseEdit("all"), parseEdit(null)]).toEqual(["one", "queue", null, null]);
    expect(worksQuery(at(editing))).toEqual({ missing: "tags" });
    const bulk = bulkHref(here, true);
    expect(worksQuery(at(bulk))).toEqual({ missing: "tags" });
    expect(bulkHref(at(bulk), false)).toBe("/admin/works?missing=tags");
  });

  it("认 open: 类型:编号; 写法不对要能认出来, 不当成没写", () => {
    expect(parseOpen(null)).toBeNull();
    expect(parseOpen("uraanime:12")).toEqual({ mediaType: "uraanime", mediaId: 12 });
    for (const bad of ["", "av", "av:", ":1", "av:x", "av:0", "av:-1", "av:1.5", "av:1:2", "av:99999999999999999999", "AV 1"]) {
      expect(parseOpen(bad), bad).toBe("invalid");
    }
    expect(parseOpen(workKey("threed", 3))).toEqual({ mediaType: "threed", mediaId: 3 });
  });

  it("打开一个人: 编号要是 UUID, 作品的写法不会被当成人", () => {
    const id = "01a0ffff-0000-7000-8000-00000000f001";
    expect(userHref(id)).toBe(`/admin/users?open=user%3A${id}`);
    expect(parseOpenUser(userKey(id))).toBe(id);
    for (const bad of [null, "", "user:", "user:12", `user:${id}x`, "anime:12", id]) expect(parseOpenUser(bad), String(bad)).toBeNull();
    expect(parseOpen("user:12")).toEqual({ mediaType: "user", mediaId: 12 });
  });

  it("用户、登录记录、运维的条件写进地址, 空的不写", () => {
    expect(usersHref({ filter: undefined, page: undefined })).toBe("/admin/users");
    expect(usersHref({ filter: "blocked", page: 2 })).toBe("/admin/users?filter=blocked&page=2");
    expect(loginsHref({ result: "failed", user: "" })).toBe("/admin/logins?result=failed");
    expect(loginsQuery(new URLSearchParams("result=failed&open=user%3Ax&user=u"))).toEqual({ result: "failed", user: "u" });
    expect(opsHref({ kind: "cache" })).toBe("/admin/ops?kind=cache");
  });
});
