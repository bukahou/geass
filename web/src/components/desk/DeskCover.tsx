/**
 * 封面 —— 所有卡片共用的那一块图。真理源: iOS `DeskCover`。
 *
 * # ⭐ 为什么是「完整显示 + 模糊背衬」而不是裁切
 * 里番封面天生混合: 实测 84% 横版、16% 竖版, 且那 16% 是永久状态 (没有横图可换)。
 * ⛔ 裁切 (object-cover) 在混合集合上没有正确答案: 取哪个比例都要切掉另一批的内容。
 * ⇒ 正片 object-contain 完整显示, 背后垫一张放大模糊的同一张图补满画框。
 *
 * ⭐ 关键性质: 比例一致时背衬【完全不可见】—— 正片铺满, 背衬被盖住。
 * 所以这不是"给所有封面加了个效果", 是给对不上的那些一个不损失内容的落点。
 *
 * ⚠️ 两个 <img> 指向同一个 URL, 浏览器命中缓存, ⛔ 不会请求两次。
 * ⚠️ 用原生 <img> 而不是 next/image: 本站 images.unoptimized=true, next/image 在这里
 *   不做任何优化, 只多一层包装和一套尺寸约束。
 */
import { cn } from "./cn";

interface DeskCoverProps {
  /** 后端拼好的完整 URL。⭐ 空串 = 这一类没有封面 (音声), ⛔ 不是数据缺失 */
  url: string;
  /** 宽 / 高 —— 由 coverAspect(mediaType) 给, ⛔ 不要在调用处自己写数字 */
  aspect: number;
  alt?: string;
  className?: string;
}

export function DeskCover({ url, aspect, alt = "", className }: DeskCoverProps) {
  return (
    <div
      className={cn("relative w-full overflow-hidden rounded-desk-cover bg-desk-sunken", className)}
      style={{ aspectRatio: aspect }}
    >
      {url === "" ? (
        <CoverFallback />
      ) : (
        <>
          {/* 背衬: 放大铺满 + 模糊。只在图与框比例不一致时露出来 */}
          <img
            src={url}
            alt=""
            aria-hidden
            loading="lazy"
            decoding="async"
            className="absolute inset-0 h-full w-full scale-110 object-cover opacity-55 blur-[14px]"
          />
          {/* 正片: 完整显示, 不裁 */}
          <img
            src={url}
            alt={alt}
            loading="lazy"
            decoding="async"
            className="absolute inset-0 h-full w-full object-contain"
          />
        </>
      )}
      {/* 0.5px 卡沿 —— 画在最上层, 否则浅色封面会和底色糊成一片 */}
      <span className="pointer-events-none absolute inset-0 rounded-desk-cover ring-[0.5px] ring-inset ring-desk-line" />
    </div>
  );
}

/**
 * 没有封面的类型 (音声) 的徽记。
 * ⛔ 不要把它当成"加载中"的占位来用 —— 那样每张真封面出现前都会闪一下徽记。
 */
function CoverFallback() {
  return (
    <div className="absolute inset-0 flex items-center justify-center">
      <img src="/logo-512.png" alt="" aria-hidden className="w-2/5 opacity-40 grayscale" />
    </div>
  );
}
