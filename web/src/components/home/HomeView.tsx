"use client";

/**
 * 首页 —— 只回答一个问题:「接下来看什么」。真理源: iOS `DeskView`。
 *
 * # 版式: 顶带 + 整幅库
 *
 *     ┌── 正在看 (横向货架) ──┬─ 今天一张 ─┐   ← 顶带: 我手头的事
 *     ├───────────────────────┴────────────┤
 *     │        最新入库 (四类各一行)         │   ← 下面: 我的仓库
 *     └────────────────────────────────────┘
 *
 * # 三档摆法, 模块本身不变 (断点照 iOS)
 *   ≥ 900   顶带左右并排 (右栏 276, ≥1180 为 300); 最新入库占满剩余高度
 *   600–899 正在看一整行; 看 / 听两张卡并排; 最新入库占满剩余高度
 *   < 600   全部竖排, 整页一条滚动
 *
 * ⭐ ≥600 时整页【不是】一条滚动: 页面固定一屏高, 最新入库在自己的卡里滚。
 *   iOS 用户原话「首页中的模块使用同一个滑动逻辑。这是不对的。」—— 翻最新入库不该把正在看推走。
 * ⚠️ < 600 退化成整页滚动: 手机上多个独立滚动区会互相抢手势 (iOS 同款)。
 *
 * # ⛔ 这里没有的东西, 各有理由 (iOS 定案)
 *   · 更新了 —— 「这里不存在更新。只有我手动导入。」
 *   · 收藏 / 在追 / 历史 —— 答的是"我留了什么", 归「我」tab。
 */
import { useState } from "react";
import { RotateCw } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { PageHeader } from "@/components/shell/PageHeader";
import { ContinuePane } from "./ContinuePane";
import { TodayListenPane, TodayWatchPane, useTodayPick } from "./TodayPanes";
import { RecentlyAddedPane } from "./RecentlyAddedPane";
import { greetingLine } from "./time";

export function HomeView() {
  const t = useTranslations("home");
  const locale = useLocale();
  const [refreshKey, setRefreshKey] = useState(0);
  const today = useTodayPick(refreshKey);

  return (
    <div className="flex flex-col min-[600px]:h-dvh">
      <PageHeader
        eyebrow={greetingLine(new Date(), locale, t)}
        title={t("title")}
        actions={
          // ⚠️ ≥600 时整页不滚 ⇒ 没有下拉刷新, 得给一个显式的刷新键 (iOS 同理)
          <button
            type="button"
            onClick={() => setRefreshKey((n) => n + 1)}
            aria-label={t("refresh")}
            className="rounded-full p-1.5 text-muted hover:bg-sunken hover:text-ink"
          >
            <RotateCw className="size-4" />
          </button>
        }
      />
      {/* 卡间实空隙 10px —— 第 1 层界限的一半靠它, 另一半靠卡沿。⛔ 不要收到 4px 以下 */}
      <div className="flex min-h-0 flex-1 flex-col gap-2.5 p-2.5">
        <div className="flex flex-col gap-2.5 min-[900px]:flex-row min-[900px]:items-stretch">
          <ContinuePane refreshKey={refreshKey} />
          <div className="flex flex-col gap-2.5 min-[600px]:max-[899px]:flex-row min-[900px]:w-[276px] min-[900px]:shrink-0 min-[1180px]:w-[300px]">
            <div className="min-w-0 flex-1">
              <TodayWatchPane today={today} />
            </div>
            <div className="min-w-0 flex-1">
              <TodayListenPane today={today} />
            </div>
          </div>
        </div>
        <RecentlyAddedPane refreshKey={refreshKey} />
      </div>
    </div>
  );
}
