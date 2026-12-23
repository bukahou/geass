"use client";

/** 侧板里打不开内容时的几句话: 没取到、不在片库、地址写错 */
import type { ReactNode } from "react";
import { SectionFailure } from "@/components/desk";
import type { Refusal } from "../refusal";
import s from "./Sheet.module.css";

export const SheetMessage = ({ title, children }: { title: string; children: ReactNode }) => (
  <div className={s.message} role="status">
    <b>{title}</b>
    <p>{children}</p>
  </div>
);

export const SheetFailure = ({ onRetry }: { onRetry: () => void }) => (
  <div className={s.failure}>
    <SectionFailure onRetry={onRetry} />
  </div>
);

export function RefusedWork({ refusal, mediaId }: { refusal: Refusal; mediaId: number }) {
  if (refusal.refused === "notFound") return <SheetMessage title="片库里没有这部作品">编号 {mediaId}。可能已经删掉了，或者编号写错了。</SheetMessage>;
  return <SheetMessage title="打不开这部作品">{refusal.message}。</SheetMessage>;
}
