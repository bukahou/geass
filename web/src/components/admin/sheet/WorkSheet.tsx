"use client";

/**
 * 作品详情侧板 —— 开着哪一部、是看还是改都写在地址里 (?open=类型:编号&edit=one), 后台任何一页都能打开, 刷新还在。
 * ⭐ 不在片库、地址写错都在侧板里说清楚, 不给空白。
 */
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { getAdminWork } from "@/api/v2/generated/admin/admin";
import type { MediaType } from "@/api/v2/generated/model";
import { BlockSkeleton } from "@/components/desk";
import { closeHref, openHref, parseEdit, parseOpen, type EditMode } from "../adminPath";
import { useAdminVersion } from "../adminVersion";
import { leave } from "../edit/leaveGuard";
import { WorkEditor } from "../edit/WorkEditor";
import { isRefusal, orRefusal } from "../refusal";
import { useReport } from "../useReport";
import { SheetFrame } from "./SheetFrame";
import { RefusedWork, SheetFailure, SheetMessage } from "./SheetMessage";
import { WorkDetails } from "./WorkDetails";
import s from "./Sheet.module.css";

export function WorkSheet() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const value = params.get("open");
  const target = parseOpen(value);
  if (value === null || target === null) return null;
  const edit = parseEdit(params.get("edit"));
  // 替换而不是新增一条历史: 关上以后再按后退, 不会又把它打开; 从看到改也一样, 后退就是关上
  const go = (href: string) => router.replace(href, { scroll: false });
  const close = () => go(closeHref(pathname, new URLSearchParams(params)));
  const open = (key: string, mode?: EditMode) => go(openHref(pathname, new URLSearchParams(params), key, mode));
  return (
    <SheetFrame label={edit ? "改资料" : "作品详情"} opener={value} onClose={() => leave(close)}>
      {target === "invalid" ? (
        <SheetMessage title="打不开这部作品">地址里的作品写得不对，应该是「类型:编号」。</SheetMessage>
      ) : edit ? (
        <WorkEditor key={value} {...target} inQueue={edit === "queue"} onBack={() => open(value)} onNext={(key) => (key ? open(key, "queue") : close())} />
      ) : (
        <LoadedWork key={value} {...target} onEdit={() => open(value, "one")} />
      )}
    </SheetFrame>
  );
}

function LoadedWork({ mediaType, mediaId, onEdit }: { mediaType: MediaType; mediaId: number; onEdit: () => void }) {
  // 改过资料、标过画质之后重取, 新的到之前留着原来的
  const { data, failed, reload } = useReport(() => orRefusal(getAdminWork(mediaType, mediaId)), useAdminVersion());
  if (failed) return <SheetFailure onRetry={reload} />;
  if (!data) return <BlockSkeleton height={420} className={s.skeleton} />;
  if (isRefusal(data)) return <RefusedWork refusal={data} mediaId={mediaId} />;
  return <WorkDetails detail={data} onEdit={onEdit} />;
}
