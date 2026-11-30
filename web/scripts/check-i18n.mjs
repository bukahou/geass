#!/usr/bin/env node
/**
 * 中日文案核对 (Web 改版 G-04)。零依赖, `node scripts/check-i18n.mjs` (在 web/ 下)。
 *
 * 查两类错:
 *   ① 两份文案的键不对称 —— zh 有 ja 没有 (或反之): 切到日语时那一处显示成键名
 *   ② 代码里用到、文案里没有的键 —— next-intl 不报构建错, 运行时才显示成 "ns.key"
 *
 * 用法的识别 (静态, 只认这两种写法, 其余算"动态键"单独计数):
 *   const t = useTranslations("me.sessions");   →  t 的命名空间是 me.sessions
 *   t("revoked")  /  t("count", { n })          →  检查 me.sessions.revoked
 * ⚠️ 模板串键 t(`links.${k}`) 无法静态展开 —— 只计数, ⛔ 不假装查过。
 *
 * ⭐ 自带阳性对照: 先在内存里删掉一个必然存在的键再跑一遍, 抓不到就说明装置坏了 (退出码 2)。
 *   一个永远报"干净"的检查器比没有更糟 —— 它让人相信已经查过了。
 */
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";

const ROOT = new URL("..", import.meta.url).pathname;
const load = (lang) => JSON.parse(readFileSync(join(ROOT, "messages", `${lang}.json`), "utf8"));

/** 把嵌套对象拍平成 "a.b.c" 键集合 (只收叶子) */
function flatten(obj, prefix = "", out = new Set()) {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === "object") flatten(v, key, out);
    else out.add(key);
  }
  return out;
}
/** 键存在 = 叶子, 或以它为前缀的叶子 (t("perm") 取整个对象的少见用法也算) */
const has = (keys, k) => keys.has(k) || [...keys].some((x) => x.startsWith(`${k}.`));

function walk(dir, out = []) {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    if (name === "generated" || name === "node_modules") continue;
    if (statSync(p).isDirectory()) walk(p, out);
    else if (/\.(tsx?|mts)$/.test(name)) out.push(p);
  }
  return out;
}

/** 扫源码: 返回 { used: [{file, key}], dynamic: n } */
function scanUsage() {
  const used = [];
  let dynamic = 0;
  for (const file of walk(join(ROOT, "src"))) {
    const src = readFileSync(file, "utf8");
    // ⚠️ 同一文件里不同组件会各自 `const t = useTranslations("…")` 绑不同命名空间 ——
    //   每个调用按【它前面最近的那次声明】解析, ⛔ 不按变量名全文件一张表 (那样后声明的会盖掉前面的)。
    const decls = [];
    for (const m of src.matchAll(/const\s+(\w+)\s*=\s*useTranslations\(\s*(?:"([^"]*)")?\s*\)/g)) decls.push({ v: m[1], ns: m[2] ?? "", at: m.index });
    for (const m of src.matchAll(/(?:const|let)\s+(\w+)\s*=\s*await\s+getTranslations\(\s*(?:"([^"]*)")?\s*\)/g)) decls.push({ v: m[1], ns: m[2] ?? "", at: m.index });
    for (const v of new Set(decls.map((d) => d.v))) {
      const call = new RegExp(`(?<![\\w.])${v}(?:\\.rich|\\.raw|\\.markup)?\\(\\s*(?:"([^"]+)"|\`)`, "g");
      for (const m of src.matchAll(call)) {
        const d = decls.filter((x) => x.v === v && x.at < m.index).at(-1);
        if (!d) continue;
        if (m[1] === undefined) dynamic++;
        else used.push({ file: relative(ROOT, file), key: d.ns ? `${d.ns}.${m[1]}` : m[1] });
      }
      // 三元式的键: t(cond ? "a" : "b") —— 两个分支都算用到 (曾因此漏掉一个不存在的键)
      const ternary = new RegExp(`(?<![\\w.])${v}\\(\\s*[^()"\`]*\\?\\s*"([^"]+)"\\s*:\\s*"([^"]+)"`, "g");
      for (const m of src.matchAll(ternary)) {
        const d = decls.filter((x) => x.v === v && x.at < m.index).at(-1);
        if (!d) continue;
        for (const k of [m[1], m[2]]) used.push({ file: relative(ROOT, file), key: d.ns ? `${d.ns}.${k}` : k });
      }
    }
  }
  return { used, dynamic };
}

function check(zh, ja, usage) {
  const zk = flatten(zh), jk = flatten(ja);
  const onlyZh = [...zk].filter((k) => !jk.has(k)).sort();
  const onlyJa = [...jk].filter((k) => !zk.has(k)).sort();
  const missing = usage.used.filter((u) => !has(zk, u.key) || !has(jk, u.key));
  return { onlyZh, onlyJa, missing };
}

const zh = load("zh"), ja = load("ja");
const usage = scanUsage();

// 阳性对照: 拿第一个被代码用到的键, 从 ja 里删掉, 必须被①②同时抓到
const probe = usage.used[0]?.key;
if (!probe) {
  console.error("阳性对照失败: 一个用到的键都没扫出来, 扫描规则坏了");
  process.exit(2);
}
const jaBroken = structuredClone(ja);
const parts = probe.split(".");
let node = jaBroken;
for (const p of parts.slice(0, -1)) node = node?.[p];
if (node) delete node[parts.at(-1)];
const control = check(zh, jaBroken, usage);
if (!control.onlyZh.includes(probe) || !control.missing.some((m) => m.key === probe)) {
  console.error(`阳性对照失败: 删掉 ja 的 ${probe} 后没被抓到, 检查器不可信`);
  process.exit(2);
}

const r = check(zh, ja, usage);
console.log(`扫描: ${usage.used.length} 处静态键, ${usage.dynamic} 处动态键 (模板串, 无法静态核对)`);
console.log(`阳性对照: 删掉 ja.${probe} → 被抓到 ✓`);
for (const k of r.onlyZh) console.log(`  只有 zh: ${k}`);
for (const k of r.onlyJa) console.log(`  只有 ja: ${k}`);
const seen = new Set();
for (const m of r.missing) {
  const id = `${m.key}@${m.file}`;
  if (seen.has(id)) continue;
  seen.add(id);
  console.log(`  代码用到但文案缺: ${m.key}  (${m.file})`);
}
const bad = r.onlyZh.length + r.onlyJa.length + seen.size;
console.log(bad ? `✗ ${bad} 处问题` : "✓ 中日文案对称, 代码用到的静态键都存在");
process.exit(bad ? 1 : 0);
