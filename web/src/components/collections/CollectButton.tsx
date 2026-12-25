"use client";

/**
 * 「加入片单」: 点开面板选片单; 已经在片单里时变色并写明在几张里。
 *
 * ⭐ 给不给这个按钮只看后端的 myState.canCollect, ⛔ 前端不列类型; 取不到时不显示 (与收藏 / 追番相同)。
 * ⭐ 访客也看得到, 点了去登录, 登录完回到这一页。
 */
import { useCallback, useRef, useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { Check, ListPlus } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/desk";
import { cn } from "@/components/desk/cn";
import { loginHref } from "@/components/shell/routes";
import a from "@/components/work/WorkActions.module.css";
import { CollectPanel } from "./CollectPanel";
import type { CollectTarget } from "./useWorkCollections";
import type { WorkCollections } from "./workCollections";

interface CollectButtonProps {
  collect: CollectTarget;
  size?: "sm";
  className?: string;
}

export function CollectButton({ collect, size, className }: CollectButtonProps) {
  const t = useTranslations("collect");
  const router = useRouter();
  const pathname = usePathname();
  if (!collect.can) return null;
  if (!collect.mine)
    return (
      <Button size={size} className={cn(a.dark, className)} onClick={() => router.push(loginHref(pathname))}>
        <ListPlus />
        {t("add")}
      </Button>
    );
  return <MineButton mine={collect.mine} size={size} className={className} />;
}

function MineButton({ mine, size, className }: { mine: WorkCollections; size?: "sm"; className?: string }) {
  const t = useTranslations("collect");
  const n = mine.useState((st) => st.rows.filter((r) => r.has).length);
  const [open, setOpen] = useState(false);
  const anchor = useRef<HTMLButtonElement>(null);
  const close = useCallback(() => setOpen(false), []);
  return (
    <>
      <Button elementRef={anchor} size={size} variant={n ? "on" : "glass"} className={cn(n ? a.darkOn : a.dark, className)} popupOpen={open} onClick={() => setOpen((v) => !v)}>
        {n ? <Check /> : <ListPlus />}
        {n === 0 ? t("add") : n === 1 ? t("inOne") : t("inSome", { n })}
      </Button>
      {open && <CollectPanel mine={mine} anchor={anchor} onClose={close} />}
    </>
  );
}
