"use client";

/**
 * 作品详情侧板 —— 开着哪一部写在地址里 (?open=类型:编号), 后台任何一页都能打开, 刷新还在。
 * ⭐ 不在片库、地址写错都在侧板里说清楚, 不给空白。
 */
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import type { ReactNode } from "react";
import { getAdminWork } from "@/api/v2/generated/admin/admin";
import type { MediaType } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionFailure } from "@/components/desk";
import { closeHref, parseOpen } from "../adminPath";
import { useQualityMarks } from "../quality/qualityMarks";
import { isRefusal, orRefusal } from "../refusal";
import { useReport } from "../useReport";
import { SheetFrame } from "./SheetFrame";
import { WorkDetails } from "./WorkDetails";
import s from "./Sheet.module.css";

export function WorkSheet() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const value = params.get("open");
  const target = parseOpen(value);
  if (value === null || target === null) return null;
  // 替换而不是新增一条历史: 关上以后再按后退, 不会又把它打开
  const close = () => router.replace(closeHref(pathname, new URLSearchParams(params)), { scroll: false });
  return (
    <SheetFrame label="作品详情" opener={value} onClose={close}>
      {target === "invalid" ? (
        <Message title="打不开这部作品">地址里的作品写得不对，应该是「类型:编号」。</Message>
      ) : (
        <LoadedWork key={value} mediaType={target.mediaType} mediaId={target.mediaId} />
      )}
    </SheetFrame>
  );
}

function LoadedWork({ mediaType, mediaId }: { mediaType: MediaType; mediaId: number }) {
  // 标过画质之后重取, 新的到之前留着原来的
  const { data, failed, reload } = useReport(() => orRefusal(getAdminWork(mediaType, mediaId)), useQualityMarks((st) => st.version));
  if (failed) {
    return (
      <div className={s.failure}>
        <SectionFailure onRetry={reload} />
      </div>
    );
  }
  if (!data) return <BlockSkeleton height={420} className={s.skeleton} />;
  if (isRefusal(data)) {
    if (data.refused === "notFound") return <Message title="片库里没有这部作品">编号 {mediaId}。可能已经删掉了，或者编号写错了。</Message>;
    return <Message title="打不开这部作品">{data.message}。</Message>;
  }
  return <WorkDetails detail={data} />;
}

const Message = ({ title, children }: { title: string; children: ReactNode }) => (
  <div className={s.message} role="status">
    <b>{title}</b>
    <p>{children}</p>
  </div>
);
