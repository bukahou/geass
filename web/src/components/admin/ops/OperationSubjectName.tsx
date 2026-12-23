"use client";

/** 操作记录里的一个对象: 作品 (点开侧板)、人 (点开侧板)、IP、哪一份缓存。已经不在了的只写编号。 */
import type { AdminOperationSubject } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { adminTypeName } from "../format";
import { OpenUserLink, OpenWorkLink } from "../OpenWorkLink";
import { hiddenName, useHidden } from "../workName";
import { cacheName } from "./cacheText";
import s from "./Ops.module.css";

export function OperationSubjectName({ subject }: { subject: AdminOperationSubject }) {
  const typeLabel = useMediaTypeLabel();
  const isHidden = useHidden();
  const { kind, mediaType, mediaId, userId, cacheKey, name, gone } = subject;
  if (kind === "work" && mediaType && mediaId !== undefined) {
    if (gone) return <span className={s.gone}>{`已不在片库的${adminTypeName(mediaType, typeLabel)} ${name}`}</span>;
    return (
      <OpenWorkLink mediaType={mediaType} mediaId={mediaId}>
        {isHidden(subject.private) ? hiddenName(mediaId) : `《${name}》`}
      </OpenWorkLink>
    );
  }
  if (kind === "account") return gone ? <span className={s.gone}>已注销的账号</span> : <OpenUserLink userId={userId}>{name}</OpenUserLink>;
  if (kind === "cache") return <>{cacheName(cacheKey, typeLabel)}</>;
  return <>{isHidden(subject.private) ? "已隐藏" : name}</>;
}
