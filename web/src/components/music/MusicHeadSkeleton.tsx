/**
 * 专辑 / 歌手头部的加载占位: 与真实头部同一个深色底与同样的列宽, 内容到来时不跳版。
 */
import { cn } from "@/components/desk/cn";
import h from "./MusicHead.module.css";

export function MusicHeadSkeleton({ round }: { round?: boolean }) {
  return (
    <section className={cn(h.head, round && h.round)} aria-busy="true">
      <div className={h.inner}>
        <div className={h.cover}>
          <i className={h.skCover} />
        </div>
        <div className={h.text}>
          <i className={h.skLine} style={{ width: 64, height: 22 }} />
          <i className={h.skLine} style={{ width: "42%", height: 56, marginTop: 14 }} />
          <i className={h.skLine} style={{ width: "26%", marginTop: 18 }} />
          <i className={h.skLine} style={{ width: "34%", marginTop: 12 }} />
        </div>
      </div>
    </section>
  );
}
