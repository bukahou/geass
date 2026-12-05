/**
 * 视频作品页 /video/{type}/{id} (带 ?play=1 就是播放态)。
 *
 * ⚠️ 路由参数是用户可控的输入: type 不在视频领域里、id 不是正整数 ⇒ 404, ⛔ 不拿去打接口。
 * ⭐ 在服务端判: 返回真正的 404 状态码, 也不让客户端组件在服务端渲染时抛「找不到」(那样水合时会多一次报错)。
 */
import { notFound } from "next/navigation";
import { sourceOf } from "@/components/browse/domain";
import { videoDomain } from "@/components/browse/domains";
import { VideoWork } from "./VideoWork";

export default async function Page({ params }: { params: Promise<{ type: string; id: string }> }) {
  const { type, id } = await params;
  const mediaId = Number(id);
  if (!sourceOf(videoDomain, type) || !Number.isInteger(mediaId) || mediaId <= 0) notFound();
  return <VideoWork type={type} id={mediaId} />;
}
