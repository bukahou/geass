import { preconnect } from "react-dom";
import { apiConfig } from "@/api/core/config";
import { VideoHome } from "@/components/video/VideoHome";
import { takeHomeSnapshot } from "@/server/homeSnapshot";

/** 网页最多多久 (秒) 在后台重做一次; 每次请求都立刻拿到现成的那份 */
export const revalidate = 60;

export default async function Page() {
  // 登录的人自己那几块、音乐一段仍由浏览器去取: 连接先建好
  preconnect(new URL(apiConfig.baseURL).origin, { crossOrigin: "anonymous" });
  return <VideoHome snapshot={await takeHomeSnapshot()} />;
}
