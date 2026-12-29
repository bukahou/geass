import type { NextConfig } from "next";

// NEXT_PUBLIC_API_URL 在构建期烙进 bundle, 没有安全的默认值 (任何默认值都是某个真实环境的地址,
// 传参失败时与成功症状相同)。缺了就让 next build / next dev 直接失败。
// 本地开发由 .env.development 提供; 镜像由 release.yml 以 --build-arg 传入。
if (!process.env.NEXT_PUBLIC_API_URL) {
  throw new Error("NEXT_PUBLIC_API_URL 未设置: 本地开发见 .env.development, 构建镜像需传 --build-arg NEXT_PUBLIC_API_URL");
}

// 这份网页是给哪个环境构建的, 后台左下角的环境标识用它。同样没有默认值: 猜错 = 在生产上显示成 dev。
const DEPLOY_ENVS = ["prod", "dev", "local"];
if (!DEPLOY_ENVS.includes(process.env.NEXT_PUBLIC_DEPLOY_ENV ?? "")) {
  throw new Error(`NEXT_PUBLIC_DEPLOY_ENV 未设置或不认识 (应为 ${DEPLOY_ENVS.join(" / ")}): 本地开发见 .env.development, 构建镜像需传 --build-arg NEXT_PUBLIC_DEPLOY_ENV`);
}

/**
 * 全站每个响应都带的头 (页面、静态文件、404 一样), 只在这里定。个别页面要更严的写在 headers() 里靠后的规则, 同名的后一条生效。
 *
 * ⛔ 不加 script-src: 页面是预先渲染的静态页, 首帧前有内联脚本 (明暗主题), Next 自己也往页面里写内联脚本,
 *    放行它们要么 'unsafe-inline' (等于没拦), 要么每次请求发一个新的 nonce (所有页面都变成每次请求现渲染)。
 *    这里只放与脚本无关的几条。
 * ⛔ 不要另加 robots.txt / robots.ts 去挡爬虫: 挡在门外就读不到 noindex, 已经收录的反而删不掉。
 */
const RESPONSE_HEADERS = [
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  // 不许别的网页用框架嵌本站; X-Frame-Options 给不认识 frame-ancestors 的旧浏览器
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Content-Security-Policy", value: "frame-ancestors 'none'; base-uri 'self'; object-src 'none'; form-action 'self'" },
  // 只关本站用不到的。⛔ 不关全屏、画中画、自动播放、屏幕常亮、加密媒体 (播放器在用或播放器可能要用),
  //   也不关动作传感器 (手机浏览器自带的播放控件靠它判断横竖屏)。
  // ⚠️ 只写浏览器认识的名字: 不认识的每打开一页就在控制台报一次错。
  { key: "Permissions-Policy", value: ["camera", "microphone", "geolocation", "display-capture", "payment", "usb", "serial", "hid", "midi"].map((name) => `${name}=()`).join(", ") },
  { key: "X-Robots-Tag", value: "noindex, nofollow" },
];

/**
 * 强制 https, 只在部署用的构建里带 (本地是 http)。
 * ⛔ 不带 includeSubDomains / preload: 同一主域名下还有别的服务, 不能替它们决定。
 */
const STRICT_TRANSPORT_SECURITY = { key: "Strict-Transport-Security", value: "max-age=31536000" };

/**
 * 唯一的构建目标: standalone (SSR) → Docker 镜像 → K8s。
 *
 * ⚠️ 2026-09-30 起【不再有静态导出】: CF Pages 的静态副本已下线 (用户裁定)。
 *   原先的 BUILD_TARGET=static 分支连同 build:static 脚本一并删除 ——
 *   作品页等动态路由本来就不支持静态导出, 留着只会让那边每次构建失败。
 */
const nextConfig: NextConfig = {
  output: "standalone",
  // 在后台重做的网页 (app/page.tsx 的 revalidate) 只留在内存里: 每个副本各一份, 不往容器里写文件
  experimental: { isrFlushToDisk: false },
  // 不在响应头里说自己是什么框架
  poweredByHeader: false,
  headers: async () => [
    {
      source: "/:path*",
      headers: process.env.NEXT_PUBLIC_DEPLOY_ENV === "local" ? RESPONSE_HEADERS : [...RESPONSE_HEADERS, STRICT_TRANSPORT_SECURITY],
    },
    // 找回密码的链接带着一次性的随机串: 这一页发出去的请求一律不说自己从哪来
    { source: "/recovery", headers: [{ key: "Referrer-Policy", value: "no-referrer" }] },
    // 首页在后台按时重做。Next 给这种页面的缺省值带 stale-while-revalidate (一年): 认它的浏览器可能先拿出很久以前的
    //   网页来用 —— 那份引用的脚本早已随发版没了。所以写明每次都要来问 (没变就是 304)。
    { source: "/", headers: [{ key: "Cache-Control", value: "private, no-cache" }] },
  ],
  /**
   * 图片一律直接用媒体 CDN 的原图 (浏览器 → CDN), 不经过网页容器。
   * ⭐ 出图地址只在 components/desk/image.ts 一处生成; 以后做缩放 (CDN 边缘缩放或预生成小图) 只改那里与这里。
   * ⚠️ 不要在这里打开 Next 自带的缩放: 它在网页容器里做, 容器 CPU 小, 一页几十张没缓存的图会排队超时,
   *   且缓存在容器里、每次发版清空, 图片流量还要经隧道从集群出去。
   */
  images: {
    unoptimized: true,
  },
};

export default nextConfig;
