"use client";

/**
 * 一段图块 (题材 / 工作室 / 导演): 段头 + 一网格压暗的图块。图由后端给 (这一项里评分最高的那部), 没有就是纯色底。
 * ⭐ 取回来的原样留着, 图块上的字在画的时候才拼 (tilesOf): 首帧之后换界面语言时跟着换。
 * ⭐ 加载时出同形的占位; 失败只在这一段说、只重试这一段; 一块都没有就整段不出现。
 */
import type { ReactNode } from "react";
import { BlockSkeleton, ImageTile, ImageTileGrid, SectionFailure, ShelfRow, useSection, type Seed } from "@/components/desk";

export interface Tile {
  key: string;
  title: string;
  sub: ReactNode;
  href: string;
  imageUrl?: string;
}

interface TileRowProps<T> {
  title: string;
  /** 段头的说明; 给函数时按块数写 (如「10 个」) */
  sub?: ReactNode | ((n: number) => ReactNode);
  load: () => Promise<T[]>;
  /** 取回来的东西 → 图块 */
  tilesOf: (items: T[]) => Tile[];
  /** 网页里已经带着的这一段 */
  seed?: Seed<T[]>;
  /** 一行四块 (矮一点); 缺省一行五块 */
  four?: boolean;
  /** 占位块数 */
  skeleton?: number;
}

export function TileRow<T>({ title, sub, load, tilesOf, seed, four, skeleton = 10 }: TileRowProps<T>) {
  const { state, reload } = useSection(load, 0, seed);
  const tiles = state.status === "loaded" ? tilesOf(state.data) : null;
  if (tiles?.length === 0) return null;
  const n = tiles?.length;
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
        {tiles?.map((x) => <ImageTile key={x.key} href={x.href} title={x.title} sub={x.sub} imageUrl={x.imageUrl} />)}
      </ImageTileGrid>
      )}
    </ShelfRow>
  );
}
