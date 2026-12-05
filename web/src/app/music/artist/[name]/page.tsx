"use client";

/**
 * 歌手页 /music/artist/{名字}。
 * ⚠️ 非英文名 (许嵩) 在网址里是百分号编码, useParams 给出的可能是编码串 ⇒ 解码一次。
 *   畸形编码 (手改的网址) 解码会抛错 ⇒ 兜住并用原值, 由后端返回空结果。
 */
import { useParams } from "next/navigation";
import { ArtistView } from "@/components/music/ArtistView";

export default function Page() {
  const raw = useParams<{ name: string }>().name ?? "";
  let name = raw;
  try {
    name = decodeURIComponent(raw);
  } catch {
    name = raw;
  }
  return <ArtistView key={name} name={name} />;
}
