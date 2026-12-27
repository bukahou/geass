// 全站响应头 (next.config.ts 的 headers) 的约定。真实响应里带没带上由 Next 决定, 这里只管「配置给的是什么」。
import { afterEach, describe, expect, it, vi } from "vitest";

/** 个别页面盖掉全站那一条的 (Next 对同名的头只发靠后的那一条) */
const STRICTER = new Map([["/recovery", "Referrer-Policy"]]);

/** 按某个构建环境读一遍真正的配置, 返回「头名 → 值」 */
async function headersOf(deployEnv: string): Promise<Map<string, string>> {
  vi.resetModules();
  vi.stubEnv("NEXT_PUBLIC_API_URL", "http://api.example.com");
  vi.stubEnv("NEXT_PUBLIC_DEPLOY_ENV", deployEnv);
  const { default: config } = await import("./next.config");
  const rules = (await config.headers?.()) ?? [];
  // 一条规则盖住全站: 分成几条就会有地址漏掉或同一个头发两遍
  expect(rules[0].source).toBe("/:path*");
  const siteWide = new Set(rules[0].headers.map(({ key }) => key));
  for (const rule of rules.slice(1)) for (const { key } of rule.headers) expect(siteWide.has(key) && STRICTER.get(rule.source) !== key, `${rule.source} 又给了一遍 ${key}`).toBe(false);
  const pairs = rules[0].headers.map(({ key, value }) => [key, value] as const);
  expect(new Set(pairs.map(([key]) => key)).size).toBe(pairs.length);
  return new Map(pairs);
}

afterEach(() => vi.unstubAllEnvs());

describe("全站响应头", () => {
  it("三种构建都带同一组, 且不说自己是什么框架", async () => {
    for (const env of ["prod", "dev", "local"]) {
      const headers = await headersOf(env);
      expect(headers.get("X-Content-Type-Options")).toBe("nosniff");
      expect(headers.get("Referrer-Policy")).toBe("strict-origin-when-cross-origin");
      expect(headers.get("X-Frame-Options")).toBe("DENY");
      expect(headers.get("X-Robots-Tag")).toBe("noindex, nofollow");
      expect(headers.get("Content-Security-Policy")).toBe("frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'self'");
    }
    const { default: config } = await import("./next.config");
    expect(config.poweredByHeader).toBe(false);
  });

  it("强制 https 只给部署用的构建, 且不波及同一主域名下的其他子域名", async () => {
    expect((await headersOf("prod")).get("Strict-Transport-Security")).toBe("max-age=31536000");
    expect((await headersOf("dev")).get("Strict-Transport-Security")).toBe("max-age=31536000");
    expect((await headersOf("local")).has("Strict-Transport-Security")).toBe(false);
  });

  it("浏览器能力: 关掉用不到的, 不碰播放要用的", async () => {
    const policy = (await headersOf("prod")).get("Permissions-Policy") ?? "";
    const closed = policy.split(", ").map((item) => {
      expect(item).toMatch(/^[a-z-]+=\(\)$/);
      return item.slice(0, item.indexOf("="));
    });
    expect(closed).toEqual(expect.arrayContaining(["camera", "microphone", "geolocation"]));
    for (const used of ["fullscreen", "picture-in-picture", "autoplay", "screen-wake-lock", "encrypted-media", "accelerometer", "gyroscope"]) expect(closed).not.toContain(used);
  });

  it("找回密码的页面发出去的请求不说自己从哪来", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "http://api.example.com");
    vi.stubEnv("NEXT_PUBLIC_DEPLOY_ENV", "prod");
    const { default: config } = await import("./next.config");
    const rules = (await config.headers?.()) ?? [];
    // 靠后的一条才算数, 所以要排在全站那一条后面
    expect(rules.findIndex((rule) => rule.source === "/recovery")).toBeGreaterThan(0);
    expect(rules.find((rule) => rule.source === "/recovery")?.headers).toEqual([{ key: "Referrer-Policy", value: "no-referrer" }]);
  });

  it("首页每次都要来问有没有新的, 浏览器不许直接拿存着的旧网页用", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "http://api.example.com");
    vi.stubEnv("NEXT_PUBLIC_DEPLOY_ENV", "prod");
    const { default: config } = await import("./next.config");
    const home = ((await config.headers?.()) ?? []).find((rule) => rule.source === "/");
    expect(home?.headers).toEqual([{ key: "Cache-Control", value: "private, no-cache" }]);
  });
});
