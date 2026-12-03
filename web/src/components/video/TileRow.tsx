"use client";

/**
 * 一段图块 (题材 / 工作室 / 导演): 段头 + 一网格压暗的图块。图由后端给 (这一项里评分最高的那部), 没有就是纯色底。
 * ⭐ 加载时出同形的占位; 失败只在这一段说、只重试这一段; 一块都没有就整段不出现。
 */
import type { ReactNode } from "react";
import { BlockSkeleton, ImageTile, ImageTileGrid, SectionFailure, ShelfRow, useSection } from "@/components/desk";

export interface Tile {
  key: string;
  title: string;
  sub: ReactNode;
  href: string;
  imageUrl?: string;
}

interface TileRowProps {
  title: string;
  /** 段头的说明; 给函数时按块数写 (如「10 个」) */
  sub?: ReactNode | ((n: number) => ReactNode);
  load: () => Promise<Tile[]>;
  /** 一行四块 (矮一点); 缺省一行五块 */
  four?: boolean;
  /** 占位块数 */
  skeleton?: number;
}

export function TileRow({ title, sub, load, four, skeleton = 10 }: TileRowProps) {
  const { state, reload } = useSection(load);
  if (state.status === "loaded" && state.data.length === 0) return null;
  const n = state.status === "loaded" ? state.data.length : undefined;
  const subText = typeof sub === "function" ? (n !== undefined ? sub(n) : undefined) : sub;
  return (
    <ShelfRow title={title} sub={subText} noArrows>
      {state.status === "failed" ? (
        <SectionFailure onRetry={reload} />
      ) : (
      <ImageTileGrid four={four}>
        {state.status === "loading" &&
          Array.from({ length: skeleton }, (_, i) => (
            <div key={i} style={{ aspectRatio: four ? "16 / 7" : "16 / 8" }} aria-hidden>
              <BlockSkeleton height="100%" />
            </div>
          ))}
        {state.status === "loaded" && state.data.map((x) => <ImageTile key={x.key} href={x.href} title={x.title} sub={x.sub} imageUrl={x.imageUrl} />)}
      </ImageTileGrid>
      )}
    </ShelfRow>
  );
}
