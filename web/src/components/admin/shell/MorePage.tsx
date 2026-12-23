"use client";

/** 更多 (窄屏底栏进来): 底栏放不下的几页, 以及宽屏左边栏里的外观、回主站、环境 */
import Link from "next/link";
import { ChevronLeft, Contrast, Moon, Sun } from "lucide-react";
import { useTheme } from "@/components/shell/theme";
import { PageHead, Panel } from "../Panel";
import { MORE_NAV } from "./adminNav";
import { EnvBox } from "./EnvBox";
import s from "./AdminShell.module.css";

const THEME = { auto: { icon: Contrast, label: "跟随系统" }, light: { icon: Sun, label: "浅色" }, dark: { icon: Moon, label: "深色" } } as const;

export function MorePage() {
  const { choice, cycle } = useTheme();
  const { icon: Icon, label } = THEME[choice];
  return (
    <>
      <PageHead title="更多" />
      <Panel>
        <div className={s.menu}>
          {MORE_NAV.map(({ href, label: name, icon: NavIcon }) => (
            <Link key={href} href={href}>
              <NavIcon aria-hidden />
              {name}
            </Link>
          ))}
          <button type="button" onClick={cycle}>
            <Icon aria-hidden />
            外观
            <small>{label}</small>
          </button>
          <Link href="/">
            <ChevronLeft aria-hidden />
            回主站
          </Link>
        </div>
      </Panel>
      <div className={s.moreEnv}>
        <EnvBox />
      </div>
    </>
  );
}
