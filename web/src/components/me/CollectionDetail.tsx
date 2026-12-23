"use client";

/**
 * 片单详情 (/me/collections/{id}) —— 头部 (片单名 + 件数) + 片单里的作品网格, 滚动加载;
 * 手建的片单可以把作品移出 (两步确认), 自动片单不能 (头部写明)。
 *
 * ⭐ 片单不存在 (后端 not_found) 用整屏的 404, 与「地址下没有东西」同一个样子。
 * ⚠️ 别人的片单由后端按归属拒绝, 前端不判断。
 */
import Link from "next/link";
import { useState } from "react";
import { ChevronLeft } from "lucide-react";
import { useTranslations } from "next-intl";
import { getCollection, removeCollectionItem } from "@/api/v2/generated/me/me";
import type { Collection, MediaCard } from "@/api/v2/generated/model";
import { ApiError } from "@/api/core/error";
import { Button, buttonClass } from "@/components/desk";
import { NotFoundView } from "@/components/auth/NotFoundView";
import { toast } from "@/store/toastStore";
import { PosterGrid } from "@/components/video/PosterGrid";
import { useMeHero } from "./meHero";
import { jstDay } from "./format";
import s from "./Me.module.css";

export function CollectionDetailPage({ id }: { id: number }) {
  const t = useTranslations("me");
  // 头部 (片单名、件数) 与成员的第一页是同一个响应
  const [c, setCollection] = useState<Collection | null>(null);
  const [gone, setGone] = useState(false);
  const [first, setFirst] = useState<MediaCard | null>(null);
  const sub = c ? (c.kind === "auto" ? t("autoCollection", { name: c.name }) : c.updatedAt ? t("updatedOn", { date: jstDay(c.updatedAt).slice(5) }) : undefined) : undefined;
  useMeHero(
    gone
      ? { hidden: true }
      : { eyebrow: `${t("mine")} · ${t("links.collections")}`, title: c?.name ?? "\u00a0", count: c ? t("itemCount", { n: c.itemCount }) : undefined, sub, feature: first },
  );

  if (gone) return <NotFoundView />;
  const manual = c?.kind === "manual";
  return (
    <div className={s.body}>
      <div className={s.filters}>
        <Link href="/me/collections" className={buttonClass({ size: "sm" })}>
          <ChevronLeft aria-hidden />
          {t("allCollections")}
        </Link>
      </div>
      <PosterGrid
        badgeFor={() => undefined}
        emptyText={t("collectionEmpty")}
        loadPage={async (cursor) => {
          try {
            const d = await getCollection(id, { limit: 40, cursor });
            if (!cursor) {
              setCollection(d.collection);
              setFirst(d.items[0] ?? null);
            }
            return d;
          } catch (e) {
            // ⭐ 不存在是正常的结果 (整屏 404), 其余失败由网格说并给重试
            if (!cursor && e instanceof ApiError && e.code === "not_found") setGone(true);
            throw e;
          }
        }}
          action={
            manual
              ? (card, hide) => (
                  <span className={s.rm}>
                    <RemoveButton
                      onConfirm={async () => {
                        try {
                          await removeCollectionItem(id, card.mediaType, card.mediaId);
                          hide();
                          toast(t("removedFromCollection", { title: card.title }));
                        } catch {
                          toast(t("removeFailed"));
                        }
                      }}
                    />
                  </span>
                )
              : undefined
          }
        />
    </div>
  );
}

/** 移出片单: 两步确认 —— 先点「移出」, 变成「确认移出？」再点才真的移; 点别处取消 */
function RemoveButton({ onConfirm }: { onConfirm: () => void }) {
  const t = useTranslations("me");
  const [armed, setArmed] = useState(false);
  return (
    <Button size="sm" variant={armed ? "danger" : "glass"} onBlur={() => setArmed(false)} onClick={() => (armed ? (setArmed(false), onConfirm()) : setArmed(true))}>
      {armed ? t("confirmRemove") : t("remove")}
    </Button>
  );
}
