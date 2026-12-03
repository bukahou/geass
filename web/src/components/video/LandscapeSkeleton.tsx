/**
 * 横版卡片架的占位: 一排与真实横版卡同形同大的块 (字压在图上, 所以只有画框)。
 * mediaType 给了就按这一类封面的原比例 (横版封面卡), 不给就是 16:9。
 */
import type { MediaType } from "@/api/v2/generated/model";
import { BlockSkeleton, Shelf, coverAspect } from "@/components/desk";

export function LandscapeSkeleton({ mediaType, count = 6 }: { mediaType?: MediaType; count?: number }) {
  const aspect = mediaType ? coverAspect(mediaType) : 16 / 9;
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
