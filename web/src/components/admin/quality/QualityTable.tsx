"use client";

/** 画质列表: 点一行打开侧板, 每行直接标; 勾选用来批量标。「少了一截」一栏把清晰度换成哪几集短了多少。窄屏一部一块。 */
import { useEffect, useRef } from "react";
import type { AdminQualityItem, AdminQualityPage } from "@/api/v2/generated/model";
import { useMediaTypeLabel } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { workKey } from "../adminPath";
import { adminTypeName, durationText } from "../format";
import { OpenWorkLink, useOpenHref, useRowLink } from "../OpenWorkLink";
import table from "../Table.module.css";
import { TypeTag } from "../TypeTag";
import { hiddenName, useHidden } from "../workName";
import { WorkThumb } from "../WorkThumb";
import { bitrateText, ClarityTag, MarkButtons, sizeText } from "./QualityBits";
import { selectionOf } from "./replacementList";
import s from "./Quality.module.css";

interface Props {
  page: AdminQualityPage;
  isSelected: (key: string) => boolean;
  /** 勾上或去掉这几行 */
  onSelect: (items: AdminQualityItem[], on: boolean) => void;
}

export function QualityTable({ page, isSelected, onSelect }: Props) {
  const body = useRef<HTMLTableSectionElement>(null);
  const markedRow = useRef<number | null>(null);
  // 标完那一行常常就从这一栏里消失, 焦点会掉到页面上: 放到补上来的那一行, 键盘可以接着标
  useEffect(() => {
    const at = markedRow.current;
    if (at === null || !body.current) return;
    markedRow.current = null;
    const rows = body.current.rows;
    if (document.activeElement === document.body) rows[Math.min(at, rows.length - 1)]?.querySelector<HTMLElement>("button")?.focus({ preventScroll: true });
  }, [page]);

  const short = page.state === "short";
  const selectableRows = page.items.filter((it) => selectionOf(it) !== null);
  const allOn = selectableRows.length > 0 && selectableRows.every((it) => isSelected(workKey(it.work.mediaType, it.work.mediaId)));
  return (
    <div className={table.scroll}>
      <table className={cn(table.table, table.flush, table.stack, s.works)}>
        <thead>
          <tr>
            <th>
              <span className={s.work}>
                <Check label="选中这一页" checked={allOn} disabled={selectableRows.length === 0} onChange={(on) => onSelect(selectableRows, on)} />
                作品
              </span>
            </th>
            <th>类型</th>
            <th>{short ? "哪里短了" : "清晰度"}</th>
            <th className={table.num}>码率</th>
            <th className={table.num}>{short ? "正常一集" : "时长"}</th>
            <th className={table.num}>观看时长</th>
            <th className={table.num}>处理</th>
          </tr>
        </thead>
        <tbody ref={body}>
          {page.items.map((item, i) => {
            const key = workKey(item.work.mediaType, item.work.mediaId);
            return (
              <Row
                key={key}
                item={item}
                short={short}
                selected={isSelected(key)}
                onSelect={(on) => onSelect([item], on)}
                onMarked={() => {
                  markedRow.current = i;
                  onSelect([item], false);
                }}
              />
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

interface RowProps {
  item: AdminQualityItem;
  short: boolean;
  selected: boolean;
  onSelect: (on: boolean) => void;
  onMarked: () => void;
}

function Row({ item, short, selected, onSelect, onMarked }: RowProps) {
  const { work, quality: q } = item;
  const typeLabel = useMediaTypeLabel();
  const hidden = useHidden()(work.private);
  const open = useOpenHref();
  const rowLink = useRowLink();
  const none = <span className={table.dim}>—</span>;
  const name = hidden ? hiddenName(work.mediaId) : work.title;
  const seconds = short ? q.normalSeconds : q.seconds;
  return (
    <tr className={cn(table.linked, selected && s.selected)} onClick={rowLink(open(work.mediaType, work.mediaId), { scroll: false })}>
      <td>
        <div className={s.work}>
          <Check label={`选中 ${name}`} checked={selected} disabled={!q.measured} onChange={onSelect} />
          <WorkThumb mediaType={work.mediaType} coverUrl={work.coverUrl} hidden={hidden} />
          <div>
            <OpenWorkLink mediaType={work.mediaType} mediaId={work.mediaId}>
              <b>{name}</b>
            </OpenWorkLink>
            <small>{hidden ? `${adminTypeName(work.mediaType, typeLabel)} · 私密空间` : work.subtitle}</small>
          </div>
        </div>
      </td>
      <td>
        <TypeTag mediaType={work.mediaType} isPrivate={work.private} />
      </td>
      {short ? (
        <td className={s.shortText}>{q.shortText}</td>
      ) : (
        <td>
          <span className={s.clarity}>
            <ClarityTag quality={q} />
            <small>{sizeText(q)}</small>
          </span>
        </td>
      )}
      <td className={cn(table.num, !q.measured && table.wideOnly)} data-label="码率">
        {q.bitrateK === undefined ? none : <span className={q.lowReason === "bitrate" || q.lowReason === "audio" ? s.lowNumber : undefined}>{bitrateText(q.bitrateK)}</span>}
        {q.sourceBitrateK !== undefined && <small className={s.source}>片源 {bitrateText(q.sourceBitrateK)}</small>}
      </td>
      <td className={cn(table.num, !q.measured && table.wideOnly)} data-label={short ? "正常一集" : "时长"}>
        {seconds ? durationText(seconds) : none}
      </td>
      <td className={cn(table.num, table.wideOnly)}>
        {work.watchedSeconds > 0 ? durationText(work.watchedSeconds) : <span className={work.viewers ? undefined : table.dim}>{work.viewers ? "看过" : "没看过"}</span>}
      </td>
      <td className={cn(table.num, !q.measured && q.mark === "none" && table.wideOnly)}>
        <MarkButtons work={work} quality={q} onMarked={onMarked} />
      </td>
    </tr>
  );
}

function Check({ label, checked, disabled, onChange }: { label: string; checked: boolean; disabled: boolean; onChange: (on: boolean) => void }) {
  return (
    <label className={s.check}>
      <input type="checkbox" aria-label={label} checked={checked} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
    </label>
  );
}
