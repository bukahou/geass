"use client";

/**
 * 标签 —— 一类作品的整个标签库: 每个标签用在多少作品上、其中多少有人看过; 没有作品在用的也列在最后。
 * ⭐ 看哪一类写在地址里 (?type=), 缺省是哪一类由后端定。点一个标签去作品页按它筛。
 * ⭐ 私密空间几类的标签名跟着顶栏的开关显示。
 */
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { getAdminTagLibrary } from "@/api/v2/generated/admin/admin";
import type { AdminTagLibrary, MediaType } from "@/api/v2/generated/model";
import { BlockSkeleton, ChipRow, ScopeChip, SectionFailure, useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useAdminVersion } from "../adminVersion";
import { worksHref } from "../adminPath";
import { adminTypeName, formatCount } from "../format";
import { useRowLink } from "../OpenWorkLink";
import grid from "../PageGrid.module.css";
import { PageHead, Panel } from "../Panel";
import { isRefusal, orRefusal } from "../refusal";
import table from "../Table.module.css";
import { useReport } from "../useReport";
import { hiddenName, useHidden } from "../workName";
import s from "./Tags.module.css";

const TAGS_PATH = "/admin/tags";

export function TagsPage() {
  // 地址里的类型原样发出去, 认不认得由后端判断
  const asked = useSearchParams().get("type") || undefined;
  const { data, loading, failed, reload } = useReport(() => orRefusal(getAdminTagLibrary({ type: asked as MediaType | undefined })), `${asked ?? ""}#${useAdminVersion()}`);
  const typeLabel = useMediaTypeLabel();
  const library = data && !isRefusal(data) ? data : null;
  return (
    <>
      <PageHead title="标签" sub={library ? summary(library, adminTypeName(library.type, typeLabel)) : undefined} />
      {failed && <SectionFailure onRetry={reload} />}
      {!failed && !data && <BlockSkeleton height={640} className={s.skeleton} />}
      {!failed && data && isRefusal(data) && (
        <Panel>
          <p className={s.refused}>
            <b>没有这一类的标签</b>
            {data.message}。
            <Link href={TAGS_PATH} className={grid.more}>
              回到标签页
            </Link>
          </p>
        </Panel>
      )}
      {!failed && library && (
        <div className={cn(s.page, loading && grid.busy)} aria-busy={loading}>
          <ChipRow label="类型">
            {library.types.map((t) => (
              <ScopeChip key={t} keepScroll selected={t === library.type} href={`${TAGS_PATH}?type=${t}`}>
                {adminTypeName(t, typeLabel)}
              </ScopeChip>
            ))}
          </ChipRow>
          <TagTable library={library} />
        </div>
      )}
    </>
  );
}

/** 「动画的标签库里有 37 个，34 个在用，其中 22 个下面的作品还没人看过」 */
function summary({ total, inUse, unwatched }: AdminTagLibrary, type: string): string {
  const used = `${type}的标签库里有 ${formatCount(total)} 个，${formatCount(inUse)} 个在用`;
  return unwatched > 0 ? `${used}，其中 ${formatCount(unwatched)} 个下面的作品还没人看过` : used;
}

function TagTable({ library }: { library: AdminTagLibrary }) {
  const rowLink = useRowLink();
  const hidden = useHidden()(library.private);
  const most = Math.max(1, ...library.items.map((t) => t.works));
  const color = library.private ? "var(--c-priv)" : "var(--c-pub)";
  const count = (n: number) => (n > 0 ? formatCount(n) : <span className={table.dim}>0</span>);
  return (
    <Panel flush>
      {hidden && <p className={s.hidden}>这一类在私密空间，标签名已隐藏，用右上角的开关显示。</p>}
      <div className={table.scroll}>
        <table className={cn(table.table, table.flush, table.stack)}>
          <thead>
            <tr>
              <th>标签</th>
              <th className={s.barColumn}>作品数，{library.private ? "紫色" : "青色"}部分有人看过</th>
              <th className={table.num}>作品</th>
              <th className={table.num}>看过</th>
              <th className={table.num}>观看记录</th>
            </tr>
          </thead>
          <tbody>
            {library.items.map((t) => {
              const href = worksHref({ type: library.type, tag: t.id });
              return (
                <tr key={t.id} className={table.linked} onClick={rowLink(href)}>
                  <td>
                    <Link href={href}>
                      <b>{hidden ? hiddenName(t.id) : t.name}</b>
                    </Link>
                  </td>
                  <td className={s.barCell}>
                    {t.works > 0 ? (
                      <span className={s.bar} style={{ width: `${(t.works / most) * 100}%` }} aria-hidden>
                        {t.watchedWorks > 0 && <i style={{ flexGrow: t.watchedWorks, background: color }} />}
                        {t.works > t.watchedWorks && <i style={{ flexGrow: t.works - t.watchedWorks, background: "var(--c-mute)" }} />}
                      </span>
                    ) : (
                      <span className={table.dim}>没有作品在用</span>
                    )}
                  </td>
                  <td className={table.num} data-label="作品">
                    {count(t.works)}
                  </td>
                  <td className={table.num} data-label="看过">
                    {count(t.watchedWorks)}
                  </td>
                  <td className={table.num} data-label="记录">
                    {count(t.watchRecords)}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </Panel>
  );
}
