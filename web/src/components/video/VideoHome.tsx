"use client";

/**
 * 视频首页 (/) —— 一进来就是满屏作品: 顶部「继续看」(有记录才出现), 下面动漫 / 剧集 / 电影各一段。
 * ⭐ 分段、取数、"查看全部"都由通用的 DomainHome 按 videoDomain 配置完成 (私密首页共用同一套)。
 */
import { DomainHome } from "@/components/browse/DomainHome";
import { videoDomain } from "@/components/browse/domains";
import { ChannelArea } from "@/components/shell/ChannelArea";
import { ContinueRow } from "./ContinueRow";

export function VideoHome() {
  return (
    <>
      <ChannelArea domain="video" />
      <DomainHome domain={videoDomain} top={<ContinueRow />} />
    </>
  );
}
