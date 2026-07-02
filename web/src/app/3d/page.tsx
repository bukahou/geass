"use client";

// 通用媒体列表页 + 资源配置 (差异全部在 config/mediaResources.ts, 见该文件头注释)
import { MediaListPage } from "@/components/media/MediaListPage";
import { mediaResources } from "@/config/mediaResources";

export default function ThreeDPage() {
  return <MediaListPage config={mediaResources.threed} />;
}
