/**
 * 横版卡片架的占位: 一排与真实横版卡 (16:9) 同形同大的块 (字压在图上, 所以只有画框)。
 */
import { BlockSkeleton, Shelf } from "@/components/desk";

export function LandscapeSkeleton({ count = 6 }: { count?: number }) {
  const aspect = 16 / 9;
  return (
    <div aria-busy="true">
      <Shelf
        items={Array.from({ length: count }, (_, i) => i)}
        landscape
        itemKey={(i) => i}
        renderItem={() => (
          <div style={{ aspectRatio: aspect }}>
            <BlockSkeleton height="100%" />
          </div>
        )}
      />
    </div>
  );
}
