"use client";

/**
 * 视频首页 (/) —— 频道区 → 首屏 (轮播 + 继续观看) → 动漫 / 剧集 / 电影 各一段 (恰好两行, 可换一换)。
 * ⭐ 分段、取数、"更多"都由通用的 DomainHome 按 videoDomain 配置完成 (私密首页共用同一套)。
 */
import { DomainHome } from "@/components/browse/DomainHome";
import { videoDomain } from "@/components/browse/domains";
import { ChannelArea } from "@/components/shell/ChannelArea";
import { HomeHero } from "./HomeHero";

export function VideoHome() {
  return (
    <>
      <ChannelArea domain="video" />
      <DomainHome domain={videoDomain} top={<HomeHero />} />
    </>
  );
}
