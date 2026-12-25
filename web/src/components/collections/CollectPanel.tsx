"use client";

/**
 * 「加入片单」的面板: 自己建的片单一行一张, 点一行就加入 / 移出, 马上生效; 最下面当场新建。
 *
 *   宽屏: 贴着按钮的一小块 (放哪见 placePanel); 窄屏: 从底部升起的一层。
 *
 * ⭐ 底部有播放条时, 面板让到它上面, 播放条照样能点。
 * ⭐ 取不到时在面板里说清楚并能重试; 一张片单都没有时直接是新建的输入框。
 */
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type RefObject } from "react";
import { createPortal } from "react-dom";
import { Check, Plus, X } from "lucide-react";
import { useTranslations } from "next-intl";
import { BlockSkeleton, SIZES, SectionFailure, hueOf, imageAttrs } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { useOverlayKeys } from "@/components/desk/useOverlayKeys";
import { usePlayerStore } from "@/store/playerStore";
import { toast } from "@/store/toastStore";
import { QuickCreate } from "./QuickCreate";
import { placePanel } from "./placePanel";
import { rowCount, type CollectionRow, type ToggleOutcome, type WorkCollections } from "./workCollections";
import s from "./CollectPanel.module.css";

interface CollectPanelProps {
  mine: WorkCollections;
  /** 点开它的那个按钮: 面板贴着它, 关上后焦点还给它 */
  anchor: RefObject<HTMLButtonElement | null>;
  onClose: () => void;
}

/** 底部播放条的上沿; 没有播放条就是窗口底边 */
const usableBottom = () => document.querySelector("[data-dock]")?.getBoundingClientRect().top ?? window.innerHeight;

export function CollectPanel({ mine, anchor, onClose }: CollectPanelProps) {
  const t = useTranslations("collect");
  const { status, rows } = mine.useState();
  const [making, setMaking] = useState(false);
  /** 只成了一半的事 (片单建好了, 作品没加进去), 留在面板里直到下一次操作 */
  const [notice, setNotice] = useState("");
  const panel = useRef<HTMLElement>(null);
  const docked = usePlayerStore((st) => st.queue.length > 0);

  useEffect(() => void mine.refresh(), [mine]);
  useOverlayKeys(panel, onClose);
  useEffect(() => {
    const opener = anchor.current;
    // 一张片单都没有时, 输入框已经自己拿了焦点
    if (!panel.current?.contains(document.activeElement)) panel.current?.focus({ preventScroll: true });
    return () => opener?.focus({ preventScroll: true });
  }, [anchor]);

  // 位置跟着按钮走: 面板或按钮变大变小、页面滚动、窗口变化时重算; 按钮滚出屏幕就关上
  useLayoutEffect(() => {
    const place = () => {
      const el = panel.current;
      const at = anchor.current?.getBoundingClientRect();
      if (!el || !at) return;
      if (at.bottom < 0 || at.top > window.innerHeight) return onClose();
      const { left, top } = placePanel(at, { width: el.offsetWidth, height: el.offsetHeight }, { width: document.documentElement.clientWidth, bottom: usableBottom() });
      el.style.setProperty("--x", `${left}px`);
      el.style.setProperty("--y", `${top}px`);
    };
    place();
    const size = new ResizeObserver(place);
    if (panel.current) size.observe(panel.current);
    // 勾上之后按钮上的字会变长
    if (anchor.current) size.observe(anchor.current);
    window.addEventListener("scroll", place, { passive: true });
    window.addEventListener("resize", place);
    return () => {
      size.disconnect();
      window.removeEventListener("scroll", place);
      window.removeEventListener("resize", place);
    };
  }, [anchor, onClose, docked]);

  const report = (row: CollectionRow) => (outcome: ToggleOutcome) => toast(t(`done.${outcome}`, { name: row.name }));
  const made = (outcome: "added" | "createdOnly", name: string) => {
    if (outcome === "added") {
      toast(t("createdAndAdded", { name }));
      return onClose();
    }
    // 收起输入框: 片单已经在列表里, 再点它一下就行 (⛔ 不留着名字, 免得再建一张同名的)
    setMaking(false);
    if (panel.current) setNotice(t("createdOnly", { name }));
    else toast(t("createdOnly", { name }));
  };
  const loaded = status === "loaded";
  return createPortal(
    <div className={cn(s.layer, docked && s.aboveDock)} onClick={(e) => e.target === e.currentTarget && onClose()}>
      <section ref={panel} className={s.panel} role="dialog" aria-label={t("add")} tabIndex={-1}>
        <header className={s.head}>
          <b>{t("add")}</b>
          <button type="button" className={s.close} onClick={onClose} aria-label={t("close")}>
            <X aria-hidden />
          </button>
        </header>
        {status === "failed" ? (
          <SectionFailure title={t("loadFailed")} hint={t("loadFailedHint")} onRetry={() => void mine.load()} />
        ) : !loaded ? (
          <div className={s.loading} aria-busy="true">
            <BlockSkeleton height={54} />
            <BlockSkeleton height={54} />
            <BlockSkeleton height={54} />
          </div>
        ) : rows.length === 0 ? (
          <p className={s.none}>{t("none")}</p>
        ) : (
          <div className={s.list}>
            {rows.map((row) => (
              <button key={row.id} type="button" className={s.row} role="checkbox" aria-checked={row.has} onClick={() => (setNotice(""), mine.toggle(row.id, report(row)))}>
                <span className={s.thumb} style={{ "--h": hueOf(row.name) } as CSSProperties}>
                  {row.covers.map((url) => (
                    <img key={url} {...imageAttrs(url, SIZES.thumb)} alt="" loading="lazy" decoding="async" />
                  ))}
                </span>
                <span className={s.text}>
                  <b>{row.name}</b>
                  <small>{t("count", { n: rowCount(row) })}</small>
                </span>
                <span className={s.check} aria-hidden>
                  <Check />
                </span>
              </button>
            ))}
          </div>
        )}
        {notice && (
          <p className={s.notice} role="alert">
            {notice}
          </p>
        )}
        {loaded &&
          (making || rows.length === 0 ? (
            <QuickCreate create={(name) => mine.create(name)} onCancel={rows.length ? () => setMaking(false) : undefined} onMade={made} />
          ) : (
            <button type="button" className={s.new} onClick={() => (setNotice(""), setMaking(true))}>
              <i aria-hidden>
                <Plus />
              </i>
              {t("new")}
            </button>
          ))}
      </section>
    </div>,
    document.body,
  );
}
