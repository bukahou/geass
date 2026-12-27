"use client";

/**
 * 登录、注册、找回、设定密码共用的版式: 剧照墙上, 左边说这一页是做什么的, 右边一张面板放表单。
 * 窄了改成上下两段, 左边只留站名、标题与一句话。
 *
 * ⭐ 始终是深色的: 面板里换掉了那几个颜色变量, 共用的表单零件与按钮跟着变。
 */
import { useEffect, useRef, type ReactNode } from "react";
import { cn } from "@/components/desk/cn";
import { useCrumbs } from "@/components/shell/chrome";
import { GateWall, Logo, gateStyles as s } from "./GateWall";

interface GatePageProps {
  /** 顶栏的「现在在哪」 */
  crumb: string;
  /** 换行处断成两行 */
  headline: string;
  hint: ReactNode;
  /** 左边多出来的 (窄了不显示) */
  aside?: ReactNode;
  /** 换到了另一个画面 (做完了、链接不能用了): 焦点放到标题上, 读屏会读出来 */
  announce?: boolean;
  /** 只给没登录的人看的页面: 读回登录态之前, 登录过的人先看不到内容 (首帧标记, 见 shell/bootMarks) */
  guestsOnly?: boolean;
  /** 就要离开这一页了: 只留底图 */
  leaving?: boolean;
  children: ReactNode;
}

export function GatePage({ crumb, headline, hint, aside, announce, guestsOnly, leaving, children }: GatePageProps) {
  useCrumbs([{ label: crumb }]);
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    if (announce) title.current?.focus();
  }, [announce]);
  return (
    <GateWall>
      {!leaving && (
        <div className={cn(s.split, guestsOnly && s.guestsOnly)}>
          <div className={s.words}>
            <Logo />
            <h1 ref={title} tabIndex={announce ? -1 : undefined}>
              {headline}
            </h1>
            <p>{hint}</p>
            {aside && <div className={s.aside}>{aside}</div>}
          </div>
          <div className={s.panel}>{children}</div>
        </div>
      )}
    </GateWall>
  );
}

/** 面板最上面的标题与一句话 */
export function PanelHead({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className={s.panelHead}>
      <h2>{title}</h2>
      {children && <p>{children}</p>}
    </div>
  );
}

/** 面板最下面「已经有账号？去登录」这类, 一条一行 */
export function PanelFoot({ children }: { children: ReactNode }) {
  return <div className={s.panelFoot}>{children}</div>;
}
