#!/usr/bin/env node
/**
 * 设计稿 ↔ 线上页面 截图对照（Web 改版验收用）。
 *
 * ⭐ 为什么能逐像素比: 设计稿的数据就是从 dev 环境的真实 v2 接口导出的 ——
 *   同一个页面、同一个窗口宽度, 两边理论上应该长得一样。差异区域 = 实现与设计不一致的地方。
 *
 * ⭐ 零依赖: Node 22 自带 WebSocket, 直接用 Chrome DevTools Protocol 驱动一个已有的无头 Chrome。
 *   ⛔ 不为它装 playwright / puppeteer。
 *
 * 用法 (所有输入都来自环境变量, ⛔ 代码里不写任何凭证 / 主机 / 本机路径):
 *   CHROME_BIN=…/chrome-headless-shell \
 *   DESIGN_SITE=…/设计/site/index.html \
 *   WEB_BASE=https://<dev 站点> API_BASE=https://<dev API> \
 *   GEASS_DEV_USER=… GEASS_DEV_PASS=… \
 *   node scripts/design-compare.mjs [页面名过滤, 逗号分隔] [--themes=light,dark] [--views=desktop,mobile]
 *
 * 输出: $OUT (缺省为系统临时目录下 design-compare-<时间>) 里的 index.html, 每页一行:
 *   设计稿 | 线上 | 差异 (红色 = 不一致的像素) + 差异占比。
 */
import { spawn } from "node:child_process";
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, existsSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const env = (k, required = true) => {
  const v = process.env[k];
  if (required && !v) { console.error(`缺少环境变量 ${k}`); process.exit(2); }
  return v;
};
const CHROME = env("CHROME_BIN"), SITE = env("DESIGN_SITE"), WEB = env("WEB_BASE").replace(/\/$/, ""), API = env("API_BASE").replace(/\/$/, "");
const USER = env("GEASS_DEV_USER"), PASS = env("GEASS_DEV_PASS");
const OUT = process.env.OUT || join(tmpdir(), `design-compare-${new Date().toISOString().replace(/[:.]/g, "-")}`);
const args = process.argv.slice(2);
const opt = (name, dflt) => (args.find((a) => a.startsWith(`--${name}=`))?.split("=")[1] || dflt).split(",");
const filter = args.find((a) => !a.startsWith("--"))?.split(",");
const THEMES = opt("themes", "light,dark"), VIEWS = opt("views", "desktop,mobile");
const VIEWPORT = { desktop: { width: 1440, height: 1000, mobile: false }, mobile: { width: 390, height: 844, mobile: true } };

/**
 * 页面对照表: [名称, 设计稿 hash 路由, 线上路径]
 * 作品 id 取 dev 库里设计稿导出过的那几部 (两边数据一致才有可比性)。
 */
const PAGES = [
  ["首页", "#/", "/"],
  ["浏览-动画", "#/video/anime", "/video?type=anime"],
  ["浏览-动画-评分", "#/video/anime/rating", "/video?type=anime&view=rating"],
  ["浏览-电影", "#/video/movie", "/video?type=movie"],
  ["浏览-剧集", "#/video/drama", "/video?type=drama"],
  ["作品-动画", "#/work/anime/810071", "/video/anime/810071"],
  ["作品-电影", "#/work/movie/300069", "/video/movie/300069"],
  ["音乐首页", "#/music", "/music"],
  ["全部专辑", "#/music/albums", "/music/albums"],
  ["全部歌曲", "#/music/songs", "/music/songs"],
  ["歌手页", "#/music/artist/%E8%AE%B8%E5%B5%A9", "/music/artist/%E8%AE%B8%E5%B5%A9"],
  ["专辑页", "#/work/album/863", "/music/album/863"],
  ["维度-工作室", "#/facet/anime/%E5%B7%A5%E4%BD%9C%E5%AE%A4/CompTown", "/video/by?type=anime&field=studio&value=CompTown&label=%E5%B7%A5%E4%BD%9C%E5%AE%A4"],
  ["私密首页", "#/private", "/private"],
  ["浏览-AV", "#/private/av", "/private?type=av"],
  ["浏览-音声", "#/private/voice", "/private?type=voice"],
  ["作品-里番", "#/private/uraanime/40", "/private/uraanime/40"],
  ["作品-AV", "#/private/av/17", "/private/av/17"],
  ["作品-音声", "#/private/voice/100", "/private/voice/100"],
  ["我的-历史", "#/me/history", "/me/history"],
  ["我的-在追", "#/me/follows", "/me/follows"],
  ["我的-收藏", "#/me/favorites", "/me/favorites"],
  ["我的-片单", "#/me/collections", "/me/collections"],
  ["我的-日记", "#/me/diary", "/me/diary"],
  ["我的-登录设备", "#/me/devices", "/me/sessions"],
  ["我的-个人信息", "#/me/profile", "/me/profile"],
  ["我的-人员管理", "#/me/users", "/me/users"],
  ["登录", "#/login", "/login"],
].filter(([n]) => !filter || filter.some((f) => n.includes(f)));

/* ───────── 极简 CDP 客户端 ───────── */
async function launch() {
  const dir = mkdtempSync(join(tmpdir(), "dc-chrome-"));
  const proc = spawn(CHROME, ["--headless", "--no-sandbox", "--hide-scrollbars", "--remote-debugging-port=0", `--user-data-dir=${dir}`,
    "--autoplay-policy=no-user-gesture-required", "--mute-audio", "about:blank"], { stdio: "ignore" });
  const portFile = join(dir, "DevToolsActivePort");
  for (let i = 0; i < 100 && !existsSync(portFile); i++) await sleep(100);
  const port = readFileSync(portFile, "utf8").split("\n")[0];
  const { webSocketDebuggerUrl } = await (await fetch(`http://127.0.0.1:${port}/json/version`)).json();
  const ws = new WebSocket(webSocketDebuggerUrl);
  await new Promise((ok, no) => { ws.onopen = ok; ws.onerror = no; });
  let id = 0; const waiting = new Map(), events = [];
  ws.onmessage = (m) => { const d = JSON.parse(m.data); if (d.id && waiting.has(d.id)) { waiting.get(d.id)(d); waiting.delete(d.id); } else events.push(d); };
  const send = (method, params = {}, sessionId) => new Promise((ok, no) => {
    const i = ++id; waiting.set(i, (d) => (d.error ? no(new Error(`${method}: ${d.error.message}`)) : ok(d.result)));
    ws.send(JSON.stringify({ id: i, method, params, sessionId }));
  });
  return { send, events, close: () => { try { ws.close(); proc.kill(); rmSync(dir, { recursive: true, force: true }); } catch {} } };
}
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms));

async function newPage(b, view, theme) {
  const { targetId } = await b.send("Target.createTarget", { url: "about:blank" });
  const { sessionId } = await b.send("Target.attachToTarget", { targetId, flatten: true });
  const s = (m, p) => b.send(m, p, sessionId);
  await s("Page.enable"); await s("Runtime.enable");
  const v = VIEWPORT[view];
  await s("Emulation.setDeviceMetricsOverride", { width: v.width, height: v.height, deviceScaleFactor: 1, mobile: v.mobile });
  await s("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: theme }] });
  return { s, close: () => b.send("Target.closeTarget", { targetId }) };
}
const evaluate = async (p, expr) => (await p.s("Runtime.evaluate", { expression: expr, awaitPromise: true, returnByValue: true })).result?.value;

/** 整页截图: 等网络与图片安静下来, 再按文档高度截 (上限 6000px) */
/**
 * 整页截图: 等网络与图片安静下来, 再截整页 (上限 6000px)。
 * ⚠️ 不用 captureBeyondViewport —— 它截图时会临时改变页面尺寸, 用 ResizeObserver 量宽度排列数的网格
 *   (TwoRowGrid) 会在那一瞬间量到很小的宽度, 截出"只有 2 列、海报巨大"的假象 (实测: 截图前页面是 7 列)。
 *   改为先把视口高度设成整页高度、等布局稳定, 再按视口截。
 */
async function shoot(p, url, view, settleMs = 2500) {
  const v = VIEWPORT[view];
  await p.s("Emulation.setDeviceMetricsOverride", { width: v.width, height: v.height, deviceScaleFactor: 1, mobile: v.mobile });
  await p.s("Page.navigate", { url });
  await sleep(settleMs);
  await evaluate(p, `Promise.all([...document.images].filter(i => !i.complete).map(i => new Promise(r => { i.onload = i.onerror = r; setTimeout(r, 4000); })))`);
  const h = Math.min(6000, await evaluate(p, "Math.max(document.documentElement.scrollHeight, document.body.scrollHeight)"));
  await p.s("Emulation.setDeviceMetricsOverride", { width: v.width, height: h, deviceScaleFactor: 1, mobile: v.mobile });
  await sleep(900);
  await evaluate(p, `Promise.all([...document.images].filter(i => !i.complete).map(i => new Promise(r => { i.onload = i.onerror = r; setTimeout(r, 3000); })))`);
  const { data } = await p.s("Page.captureScreenshot", { format: "png" });
  return data;
}

/** 在浏览器里算像素差 (data URL 不会污染 canvas): 返回差异图与差异占比 */
async function diff(p, a, b) {
  return evaluate(p, `(async () => {
    const load = (src) => new Promise((ok) => { const i = new Image(); i.onload = () => ok(i); i.src = src; });
    const [A, B] = await Promise.all([load("data:image/png;base64,${a}"), load("data:image/png;base64,${b}")]);
    const w = Math.max(A.width, B.width), h = Math.max(A.height, B.height);
    const ctx = (img) => { const c = document.createElement("canvas"); c.width = w; c.height = h; const x = c.getContext("2d"); x.fillStyle = "#fff"; x.fillRect(0, 0, w, h); x.drawImage(img, 0, 0); return x.getImageData(0, 0, w, h); };
    const da = ctx(A), db = ctx(B);
    const out = document.createElement("canvas"); out.width = w; out.height = h; const o = out.getContext("2d"); const od = o.createImageData(w, h);
    let n = 0;
    for (let i = 0; i < da.data.length; i += 4) {
      const d = Math.abs(da.data[i] - db.data[i]) + Math.abs(da.data[i + 1] - db.data[i + 1]) + Math.abs(da.data[i + 2] - db.data[i + 2]);
      const g = (da.data[i] + da.data[i + 1] + da.data[i + 2]) / 3;
      if (d > 48) { n++; od.data.set([230, 40, 40, 255], i); } else od.data.set([g, g, g, 70], i);
    }
    o.putImageData(od, 0, 0);
    return { png: out.toDataURL("image/png").split(",")[1], ratio: n / (w * h), size: [A.width, A.height, B.width, B.height] };
  })()`);
}

async function login() {
  const r = await fetch(`${API}/api/auth/login`, { method: "POST", headers: { "Content-Type": "application/json", "User-Agent": "design-compare" }, body: JSON.stringify({ username: USER, password: PASS }) });
  if (!r.ok) { console.error("登录失败", r.status); process.exit(1); }
  return r.json();
}

/* ───────── 主流程 ───────── */
mkdirSync(OUT, { recursive: true });
let auth = await login();
// ⚠️ 结构必须与 web/src/store/authStore.ts 的 persist (name="geass-auth", partialize) 一致
// ⚠️ version 不写死: zustand persist 版本号不一致时会把整条登录态丢掉 (写错就被当成旧格式清空)。
// 版本号取自源码 authStore.ts 的 persist({ version: N }) —— 工具与它同仓, 改版本号时这里自动跟上。
// (运行时读不可靠: 站点只在登出 / 登录时才写 localStorage, 打开首页并不写)
const PERSIST_VERSION = (() => {
  const src = readFileSync(new URL("../src/store/authStore.ts", import.meta.url), "utf8");
  const m = src.match(/^\s*version:\s*(\d+),/m);
  if (!m) { console.error("在 src/store/authStore.ts 里找不到 persist version"); process.exit(1); }
  return +m[1];
})();
// tokenExpiry 是前端的【会话窗口】(过了就整个登出), 不是 access token 的有效期 —— 只需覆盖本次运行, 取一天。
const authStateFor = (version) => JSON.stringify({ state: { user: auth.user, token: auth.accessToken, refreshToken: auth.refreshToken,
  tokenExpiry: Date.now() + 24 * 60 * 60e3, isAuthenticated: true }, version });
const b = await launch();
const rows = [];
try {
  for (const view of VIEWS) for (const theme of THEMES) {
    const p = await newPage(b, view, theme);
    // ⚠️ 每组重新登录: 刷新令牌是轮换的 —— 沿用开头那组, 前一组页面早已把它换掉, 访问令牌一过期就被踢回登录页
    auth = await login();
    // 线上: 先进站点写入登录态与"隐私遮罩已看过", 之后每个页面都带着
    await p.s("Page.navigate", { url: WEB + "/login" }); await sleep(1500);
    const version = PERSIST_VERSION;
    await evaluate(p, `localStorage.setItem("geass-auth", ${JSON.stringify(authStateFor(version))}); localStorage.setItem("geass:privacy-veil:last-seen", String(Date.now() + 864e5)); true`);
    // 设计稿: 切到「已登录」(设计稿自己的开关, 存在它自己的源里)
    await p.s("Page.navigate", { url: pathToFileURL(SITE).href }); await sleep(800);
    await evaluate(p, `localStorage.setItem("geass3-auth", "1"); true`);
    for (const [name, hash, path] of PAGES) {
      const tag = `${name}·${view}·${theme}`; process.stdout.write(`${tag} … `);
      const proto = await shoot(p, `${pathToFileURL(SITE).href}${hash}`, view);
      const live = await shoot(p, WEB + path, view, 3500);
      const d = await diff(p, proto, live);
      const base = `${rows.length}`.padStart(3, "0");
      writeFileSync(join(OUT, `${base}-design.png`), Buffer.from(proto, "base64"));
      writeFileSync(join(OUT, `${base}-live.png`), Buffer.from(live, "base64"));
      writeFileSync(join(OUT, `${base}-diff.png`), Buffer.from(d.png, "base64"));
      rows.push({ base, name, view, theme, path, ratio: d.ratio, size: d.size });
      console.log(`差异 ${(d.ratio * 100).toFixed(1)}%`);
    }
    await p.close();
  }
} finally { b.close(); }

const html = `<!doctype html><meta charset="utf-8"><title>设计稿对照</title>
<style>body{font-family:system-ui,sans-serif;margin:16px;background:#f2f4f2;color:#161d19}h1{font-size:20px}
.row{background:#fff;border:1px solid #ccd;border-radius:10px;margin:14px 0;padding:10px}.head{display:flex;gap:12px;align-items:baseline;margin-bottom:8px}
.head b{font-size:15px}.bad{color:#b3402e;font-weight:700}.ok{color:#2f7a4f;font-weight:700}.cols{display:grid;grid-template-columns:repeat(3,1fr);gap:8px}
.cols figure{margin:0}.cols figcaption{font-size:12px;color:#555;margin-bottom:4px}.cols img{width:100%;border:1px solid #ddd}
.mobile .cols{grid-template-columns:repeat(3,260px)}</style>
<h1>设计稿 ↔ 线上 对照（${new Date().toLocaleString("zh-CN")}）</h1><p>红色 = 不一致的像素。差异占比只作提示：数据随时间变化（新入库、观看记录）也会产生差异。</p>
${rows.map((r) => `<div class="row ${r.view}"><div class="head"><b>${r.name}</b><span>${r.view} · ${r.theme}</span><code>${r.path}</code>
<span class="${r.ratio > 0.03 ? "bad" : "ok"}">差异 ${(r.ratio * 100).toFixed(1)}%</span><small>设计 ${r.size[0]}×${r.size[1]} / 线上 ${r.size[2]}×${r.size[3]}</small></div>
<div class="cols"><figure><figcaption>设计稿</figcaption><img loading="lazy" src="${r.base}-design.png"></figure><figure><figcaption>线上</figcaption><img loading="lazy" src="${r.base}-live.png"></figure><figure><figcaption>差异</figcaption><img loading="lazy" src="${r.base}-diff.png"></figure></div></div>`).join("")}`;
writeFileSync(join(OUT, "index.html"), html);
console.log(`\n报告: ${join(OUT, "index.html")}`);
