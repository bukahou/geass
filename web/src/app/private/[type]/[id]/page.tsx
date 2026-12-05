/**
 * 私密作品页 /private/{type}/{id} —— 与视频作品页同一个排法; 音声是自己的页 (纯音频)。
 *
 * ⚠️ 路由参数是用户可控的输入: type 不在私密领域里、id 不是正整数 ⇒ 404, ⛔ 不拿去打接口。
 * ⭐ 在服务端判 (理由同视频作品页)。权限与隐私遮罩在 /private 的路由布局里, 这里不再套一次。
 */
import { notFound } from "next/navigation";
import { sourceOf } from "@/components/browse/domain";
import { privateDomain } from "@/components/browse/domains";
import { PrivateWork } from "./PrivateWork";

export default async function Page({ params }: { params: Promise<{ type: string; id: string }> }) {
  const { type, id } = await params;
  const mediaId = Number(id);
  if (!sourceOf(privateDomain, type) || !Number.isInteger(mediaId) || mediaId <= 0) notFound();
  return <PrivateWork type={type} id={mediaId} />;
}
