"use client";

/**
 * 画质 —— 哪些作品清晰度低、码率低、少了一截; 标成「要换源」收进清单, 或「就这样」不再列出来。
 * ⭐ 什么算偏低、算少一截、标记什么时候失效都是后端的结论, 这里只排版。条件全在地址里, 取值原样交给后端。
 */
import { useSearchParams } from "next/navigation";
import { listAdminQuality, listAdminQualitySelection } from "@/api/v2/generated/admin/admin";
import type { AdminQualityPage, AdminQualitySelectionItem, ListAdminQualityParams, MediaType } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, SectionFailure, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { toast } from "@/store/toastStore";
import { qualityHref, qualityQuery, type QualityQuery } from "../adminPath";
import { useAdminVersion } from "../adminVersion";
import { adminTypeName, formatCount, monthDayText } from "../format";
import { ClearFilters, Empty, Pager, PastLastPage } from "../ListParts";
import grid from "../PageGrid.module.css";
import { PageHead, Panel } from "../Panel";
import { isRefusal, orRefusal } from "../refusal";
import selectionStyles from "../selection/Selection.module.css";
import { useSelection } from "../selection/useSelection";
import { useReport } from "../useReport";
import { BulkBar } from "./BulkBar";
import { QualityFilters } from "./QualityFilters";
import { QualityTable } from "./QualityTable";
import { QualityTypes } from "./QualityTypes";
import { copyText, replacementText, selectionOf } from "./replacementList";
import s from "./Quality.module.css";

export function QualityPage() {
  const query = qualityQuery(new URLSearchParams(useSearchParams()));
  const version = useAdminVersion();
  // 地址里的字串原样当参数发出去: 合不合法由后端判断
  const { data, loading, failed, reload } = useReport(() => orRefusal(listAdminQuality(query as unknown as ListAdminQualityParams)), `${JSON.stringify(query)}#${version}`);
  const page = data && !isRefusal(data) ? data : null;
  const refused = data && isRefusal(data) ? data : null;
  const filter = JSON.stringify({ ...query, page: undefined });
  const selection = useSelection<AdminQualitySelectionItem>(filter);

  const selectAll = async () => {
    const all = await listAdminQualitySelection({ ...query, page: undefined } as unknown as ListAdminQualityParams);
    selection.select(all.items.slice(0, page?.markLimit), true);
  };
  return (
    <>
      <PageHead title="画质" sub={page ? measuredText(page) : undefined} right={page && page.replaceTotal > 0 ? <CopyReplacements total={page.replaceTotal} /> : undefined} />
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={640} className={s.skeleton} />}
      {!failed && refused && (
        <Panel>
          <Empty title="没法按这个条件找">
            {refused.message}。<ClearFilters href={qualityHref({})} />
          </Empty>
        </Panel>
      )}
      {!failed && page && (
        <div className={cn(s.page, selectionStyles.host, loading && grid.busy)} aria-busy={loading}>
          <QualityTypes page={page} query={query} />
          <QualityFilters page={page} query={query} />
          <Panel flush>
            {page.items.length > 0 ? (
              <QualityTable page={page} isSelected={selection.has} onSelect={(items, on) => selection.select(items.flatMap((it) => selectionOf(it) ?? []), on)} />
            ) : (
              <NoWorks page={page} query={query} />
            )}
            {page.items.length > 0 && <Pager page={page} hrefOf={(n) => qualityHref({ ...query, page: n })} />}
          </Panel>
          <p className={s.note}>{page.state === "short" ? SHORT_NOTE : BITRATE_NOTE}</p>
          {selection.items.length > 0 && <BulkBar page={page} selection={selection} onSelectAll={selectAll} />}
        </div>
      )}
    </>
  );
}

const SHORT_NOTE = "同一部里其他集几乎一样长，只有这几集短，多半是下载或转码时缺了结尾；第一集和最后一集也可能本来就短，点开看结尾再定。";
const BITRATE_NOTE =
  "码率量的是现在播放的文件。转码会把太低的码率垫高，所以片源码率低得多的也一起写出来，看那个更准。数字看不出「低清放大」的片子，这种要点开看过再标。标记只影响后台，主站照常显示。";

function measuredText({ overall, measuredAt }: AdminQualityPage): string {
  const measured = formatCount(overall.total - overall.unmeasured);
  const at = measuredAt ? `，最近一次 ${monthDayText(measuredAt)}` : "";
  return overall.unmeasured > 0 ? `量过 ${measured} 部，还有 ${formatCount(overall.unmeasured)} 部没量${at}` : `${measured} 部都量过${at}`;
}

/** 复制全部类型里标了「要换源」的 */
function CopyReplacements({ total }: { total: number }) {
  const typeLabel = useMediaTypeLabel();
  const copy = async () => {
    const name = (t: MediaType) => adminTypeName(t, typeLabel);
    let count = 0;
    const text = listAdminQualitySelection({ state: "replace" }).then(({ items }) => {
      count = items.length;
      return replacementText(items, name);
    });
    await copyText(text).then(
      () => toast(`已复制 ${formatCount(count)} 部：类型、编号、标题、画面大小、码率`),
      () => toast("没有复制成，请再试一次"),
    );
  };
  return (
    <span className={s.copy}>
      <small>清单里是真实标题，不受私密开关影响</small>
      <Button size="sm" onClick={copy}>
        复制换源清单（{formatCount(total)}）
      </Button>
    </span>
  );
}

function NoWorks({ page, query }: { page: AdminQualityPage; query: QualityQuery }) {
  if (page.total > 0) return <PastLastPage page={page} hrefOf={(n) => qualityHref({ ...query, page: n })} />;
  if (page.state === "replace") return <Empty title="还没有要换源的">在「没处理」里点「要换源」，会收到这里，可以一次复制成清单。</Empty>;
  if (page.state === "accepted") return <Empty title="还没有标过「就这样」的">标过的不再列在「没处理」里；文件换过之后会自己回去。</Empty>;
  return (
    <Empty title="没有符合条件的">
      换一个条件看看，或者 <ClearFilters href={qualityHref({})} />
    </Empty>
  );
}
