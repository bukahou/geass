"use client";

/**
 * 作品 —— 九类放在一起找: 按范围、类型、缺哪项资料、有没有人看过、标签、搜索筛, 五列可排序。
 * ⭐ 筛选、排序、页码全在地址里, 取值原样交给后端; 过滤、排序、分页、计数都是后端的结果, 这里只排版。
 * ⭐ 勾几部一起改 (批量条 → 批量改的侧板), 或把筛出来缺资料的一部一部补过去 (逐个补)。
 * ⭐ 后端不认的条件 (地址写错、标签已经没了) 显示它说的原因, 不悄悄当成没筛。
 */
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { listAdminWorks, listAdminWorkSelection } from "@/api/v2/generated/admin/admin";
import type { AdminWorkPage, AdminWorkRef, ListAdminWorksParams } from "@/api/v2/generated/model";
import { BlockSkeleton, Button, SectionFailure, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { toast } from "@/store/toastStore";
import { BULK_PARAM, bulkHref, openHref, worksHref, worksQuery, type WorksQuery } from "../adminPath";
import { useAdminVersion } from "../adminVersion";
import { BulkEditor } from "../edit/BulkEditor";
import { useWorkQueue } from "../edit/workQueue";
import { adminTypeName, formatCount } from "../format";
import { ClearFilters, Empty, Pager, PastLastPage } from "../ListParts";
import grid from "../PageGrid.module.css";
import { PageHead, Panel } from "../Panel";
import { isRefusal, orRefusal } from "../refusal";
import selectionStyles from "../selection/Selection.module.css";
import { useSelection } from "../selection/useSelection";
import { AdminSearch } from "../shell/AdminSearch";
import { useReport } from "../useReport";
import { WorksBulkBar } from "./WorksBulkBar";
import { WorksFilters } from "./WorksFilters";
import { WorksTable } from "./WorksTable";
import s from "./Works.module.css";

export function WorksPage() {
  const router = useRouter();
  const params = new URLSearchParams(useSearchParams());
  const query = worksQuery(params);
  const version = useAdminVersion();
  // 地址里的字串原样当参数发出去: 合不合法由后端判断
  const { data, loading, failed, reload } = useReport(() => orRefusal(listAdminWorks(query as ListAdminWorksParams)), `${JSON.stringify(query)}#${version}`);
  const typeLabel = useMediaTypeLabel();
  const page = data && !isRefusal(data) ? data : null;
  const refused = data && isRefusal(data) ? data : null;
  const selection = useSelection<AdminWorkRef>(JSON.stringify({ ...query, page: undefined }));
  const closeBulk = () => router.replace(bulkHref(params, false), { scroll: false });
  const leftOut = page?.unrecordedTypes.map((t) => adminTypeName(t, typeLabel)).join("、");
  return (
    <>
      <PageHead title="作品" sub={page ? `符合条件的 ${formatCount(page.total)} 部${leftOut ? `，${leftOut}不记观看，不在内` : ""}` : undefined} right={page && page.total > 0 && canFillIn(query) ? <FillInOneByOne page={page} query={query} /> : undefined} />
      <AdminSearch />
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
        <div className={cn(s.page, selectionStyles.host, loading && grid.busy)} aria-busy={loading}>
          <WorksFilters page={page} query={query} />
          <Panel flush>
            {page.items.length > 0 ? <WorksTable page={page} query={query} selection={selection} /> : <NoWorks page={page} query={query} />}
            {page.items.length > 0 && <Pager page={page} hrefOf={(n) => worksHref({ ...query, page: n })} />}
          </Panel>
          {selection.items.length > 0 && (
            <WorksBulkBar
              page={page}
              selection={selection}
              onSelectAll={async () => selection.select((await listAdminWorkSelection(allOf(query))).items.slice(0, page.editLimit), true)}
              editHref={bulkHref(params, true)}
            />
          )}
        </div>
      )}
      {params.has(BULK_PARAM) && (
        <BulkEditor
          works={selection.items}
          onClose={closeBulk}
          onSaved={() => {
            selection.clear();
            closeBulk();
          }}
        />
      )}
    </>
  );
}

const allOf = (query: WorksQuery) => ({ ...query, page: undefined }) as ListAdminWorksParams;

/** 按「缺什么」筛着、而且缺的能在后台补 (封面要走脚本) */
const canFillIn = ({ missing }: WorksQuery) => !!missing && missing !== "cover";

/** 逐个补: 把符合条件的全部按现在的次序记下来, 从第一部开始 */
function FillInOneByOne({ page, query }: { page: AdminWorkPage; query: WorksQuery }) {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const start = useWorkQueue((st) => st.start);
  const [loading, setLoading] = useState(false);
  const begin = async () => {
    setLoading(true);
    const items = await listAdminWorkSelection(allOf(query)).then(
      (all) => start(all.items),
      () => null,
    );
    setLoading(false);
    if (!items || items.length === 0) return toast("没有取到这一批，请再试一次");
    router.push(openHref(pathname, new URLSearchParams(params), items[0], "queue"), { scroll: false });
  };
  return (
    <Button size="sm" variant="pri" disabled={loading} onClick={begin}>
      逐个补这 {formatCount(page.total)} 部
    </Button>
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
