"use client";

/**
 * 剧照: 网格 (默认两行, 多的「展开全部 N 张」) + 点开是图集 (左右翻页 / ← → / 缩略图条 / Esc / 点空白关闭)。
 *
 * ⚠️ 2026-10-10 用户反馈: 原来是隐藏滚动条的横向一排, 桌面鼠标翻不到后面 —— ⛔ 不要再用隐藏滚动条的横排。
 * ⭐ 网格里统一按横版比例裁 (剧照多为 16:10), 图集里完整显示 (竖版剧照也能看全)。
 */
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useTranslations } from "next-intl";
import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { cn } from "@/components/desk/cn";

export function Stills({ urls }: { urls: string[] }) {
  const t = useTranslations("work");
  const grid = useRef<HTMLDivElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [perTwoRows, setPerTwoRows] = useState(urls.length);
  const [open, setOpen] = useState<number | null>(null);

  // 量列数 → 两行能放几张 (不足两行时不显示「展开全部」)
  useLayoutEffect(() => {
    const el = grid.current;
    if (!el) return;
    const measure = () => setPerTwoRows(getComputedStyle(el).gridTemplateColumns.split(" ").length * 2);
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const shown = expanded ? urls : urls.slice(0, perTwoRows);

  return (
    <section className="flex flex-col gap-3">
      <header className="flex items-baseline gap-2">
        <h2 className="font-serif text-section font-extrabold text-ink">{t("stills")}</h2>
        <span className="font-mono text-numeric text-faint">{urls.length}</span>
        <span className="flex-1" />
        <button type="button" className="zone-tool" onClick={() => setOpen(0)}>
          {t("gallery")}
        </button>
      </header>
      <div ref={grid} className="stills-grid">
        {shown.map((u, i) => (
          <button key={u} type="button" className="still" onClick={() => setOpen(i)} aria-label={t("stillN", { n: i + 1 })}>
            <img src={u} alt="" loading="lazy" />
          </button>
        ))}
      </div>
      {urls.length > perTwoRows && (
        <button type="button" className="w-fit text-more text-accent-text hover:underline" onClick={() => setExpanded((v) => !v)}>
          {expanded ? t("collapse") : t("expandAll", { n: urls.length })}
        </button>
      )}
      {open !== null && <Gallery urls={urls} start={open} onClose={() => setOpen(null)} />}
    </section>
  );
}

function Gallery({ urls, start, onClose }: { urls: string[]; start: number; onClose: () => void }) {
  const t = useTranslations("work");
  const [i, setI] = useState(start);
  const strip = useRef<HTMLDivElement>(null);
  const go = useCallback((k: number) => setI((x) => (k >= 0 && k < urls.length ? k : x)), [urls.length]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "ArrowLeft") go(i - 1);
      else if (e.key === "ArrowRight") go(i + 1);
      else if (e.key === "Escape") onClose();
    };
    document.addEventListener("keydown", onKey);
    document.body.style.overflow = "hidden";
    return () => {
      document.removeEventListener("keydown", onKey);
      document.body.style.overflow = "";
    };
  }, [i, go, onClose]);
  useEffect(() => {
    strip.current?.querySelector<HTMLElement>("[aria-current='true']")?.scrollIntoView({ inline: "center", block: "nearest" });
  }, [i]);

  return createPortal(
    <div className="gallery" role="dialog" aria-modal="true" onClick={(e) => e.target === e.currentTarget && onClose()}>
      <button type="button" className="g-close" onClick={onClose} aria-label={t("close")}>
        <X className="size-4" />
      </button>
      <button type="button" className="g-nav l" disabled={i === 0} onClick={() => go(i - 1)} aria-label={t("prevStill")}>
        <ChevronLeft className="size-6" />
      </button>
      <figure className="g-stage" onClick={(e) => e.target === e.currentTarget && onClose()}>
        <img src={urls[i]} alt="" />
        <figcaption className="font-mono">
          {i + 1} / {urls.length}
        </figcaption>
      </figure>
      <button type="button" className="g-nav r" disabled={i === urls.length - 1} onClick={() => go(i + 1)} aria-label={t("nextStill")}>
        <ChevronRight className="size-6" />
      </button>
      <div ref={strip} className="g-strip">
        {urls.map((u, k) => (
          <button key={u} type="button" aria-current={k === i ? "true" : undefined} className={cn(k === i && "on")} onClick={() => go(k)}>
            <img src={u} alt="" loading="lazy" />
          </button>
        ))}
      </div>
    </div>,
    document.body,
  );
}
