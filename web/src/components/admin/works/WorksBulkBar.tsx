"use client";

/** 作品页的批量条: 选的都是同一类才能一起改 (各类的字段与标签库不同) */
import Link from "next/link";
import type { AdminWorkPage, AdminWorkRef } from "@/api/v2/generated/model";
import { buttonClass } from "@/components/desk";
import { BULK_OPENER } from "../edit/BulkEditor";
import type { Selection } from "../selection/useSelection";
import { SelectionBar } from "../selection/SelectionBar";

interface Props {
  page: AdminWorkPage;
  selection: Selection<AdminWorkRef>;
  onSelectAll: () => Promise<void>;
  editHref: string;
}

export function WorksBulkBar({ page, selection: { items, clear }, onSelectAll, editHref }: Props) {
  const types = new Set(items.map((w) => w.mediaType)).size;
  return (
    <SelectionBar
      count={items.length}
      selectable={page.total}
      limit={page.editLimit}
      onSelectAll={onSelectAll}
      onClear={clear}
      note={types > 1 ? `选了 ${types} 类作品，标签和字段各类不同，一次只能改一类` : items.length > page.editLimit ? `一次最多改 ${page.editLimit} 部` : undefined}
    >
      {types === 1 && items.length <= page.editLimit && (
        <Link href={editHref} scroll={false} data-work={BULK_OPENER} className={buttonClass({ variant: "pri", size: "sm" })}>
          批量改标签和字段
        </Link>
      )}
    </SelectionBar>
  );
}
