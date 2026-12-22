"use client";

/** 小标: 作品类型 (私密的紫底)、缺哪些资料 (黄底) */
import type { AdminMetadataField, MediaType } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { adminTypeName } from "./format";
import { missingText } from "./metadataFields";
import s from "./TypeTag.module.css";

export function TypeTag({ mediaType, isPrivate }: { mediaType: MediaType; isPrivate: boolean }) {
  const typeLabel = useMediaTypeLabel();
  return <span className={cn(s.tag, isPrivate && s.private)}>{adminTypeName(mediaType, typeLabel)}</span>;
}

export function MissingTag({ missing }: { missing: AdminMetadataField[] }) {
  const text = missingText(missing);
  return text ? <span className={cn(s.tag, s.warn)}>{text}</span> : <span className={s.fine}>完整</span>;
}
