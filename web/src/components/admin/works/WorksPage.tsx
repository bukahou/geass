"use client";

/**
 * 作品 —— 九类放在一起找: 按范围、类型、缺哪项资料、有没有人看过、标签、搜索筛, 五列可排序。
 * ⭐ 筛选、排序、页码全在地址里, 取值原样交给后端; 过滤、排序、分页、计数都是后端的结果, 这里只排版。
 * ⭐ 后端不认的条件 (地址写错、标签已经没了) 显示它说的原因, 不悄悄当成没筛。
 */
import { useSearchParams } from "next/navigation";
import { listAdminWorks } from "@/api/v2/generated/admin/admin";
import type { AdminWorkPage, ListAdminWorksParams } from "@/api/v2/generated/model";
import { BlockSkeleton, SectionFailure, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { worksHref, worksQuery, type WorksQuery } from "../adminPath";
import { adminTypeName, formatCount } from "../format";
import { ClearFilters, Empty, Pager, PastLastPage } from "../ListParts";
import grid from "../PageGrid.module.css";
import { PageHead, Panel } from "../Panel";
import { isRefusal, orRefusal } from "../refusal";
import { AdminSearch } from "../shell/AdminSearch";
import { useReport } from "../useReport";
import { WorksFilters } from "./WorksFilters";
import { WorksTable } from "./WorksTable";
import s from "./Works.module.css";

export function WorksPage() {
  const query = worksQuery(new URLSearchParams(useSearchParams()));
  // 地址里的字串原样当参数发出去: 合不合法由后端判断
  const { data, loading, failed, reload } = useReport(() => orRefusal(listAdminWorks(query as ListAdminWorksParams)), JSON.stringify(query));
  const typeLabel = useMediaTypeLabel();
  const page = data && !isRefusal(data) ? data : null;
  const refused = data && isRefusal(data) ? data : null;
  const leftOut = page?.unrecordedTypes.map((t) => adminTypeName(t, typeLabel)).join("、");
  return (
    <>
      <PageHead title="作品" sub={page ? `符合条件的 ${formatCount(page.total)} 部${leftOut ? `，${leftOut}不记观看，不在内` : ""}` : undefined} />
      <AdminSearch className={s.phoneSearch} />
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={640} className={s.skeleton} />}
      {!failed && refused && (
        <Panel>
          <Empty title="没法按这个条件找">
            {refused.message}。<ClearFilters href={worksHref({})} />
          </Empty>
        </Panel>
      )}
      {!failed && page && (
        <div className={cn(s.page, loading && grid.busy)} aria-busy={loading}>
          <WorksFilters page={page} query={query} />
          <Panel flush>
            {page.items.length > 0 ? <WorksTable page={page} query={query} /> : <NoWorks page={page} query={query} />}
            {page.items.length > 0 && <Pager page={page} hrefOf={(n) => worksHref({ ...query, page: n })} />}
          </Panel>
        </div>
      )}
    </>
  );
}

function NoWorks({ page, query }: { page: AdminWorkPage; query: WorksQuery }) {
  if (page.total > 0) return <PastLastPage page={page} hrefOf={(n) => worksHref({ ...query, page: n })} />;
  return (
    <Empty title="没有符合条件的作品">
      换一个类型，或者 <ClearFilters href={worksHref({})} />
    </Empty>
  );
}
