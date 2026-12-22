"use client";

/** 后台顶栏: 左边是搜作品 (窄屏换成站名与环境); 右边是私密作品的显示开关 (窄屏只剩图标) */
import Link from "next/link";
import { Eye, EyeOff } from "lucide-react";
import { AdminSearch } from "./AdminSearch";
import { EnvTag } from "./EnvBox";
import { usePrivateDisplay } from "./privateDisplay";
import s from "./AdminShell.module.css";

export function AdminTopBar() {
  const { shown, toggle } = usePrivateDisplay();
  const label = shown ? "正在显示私密作品" : "私密作品已隐藏";
  return (
    <header className={s.top}>
      <div className={s.brand}>
        <Link href="/admin" aria-label="Geass 后台">
          geass<i aria-hidden />
        </Link>
        <EnvTag />
      </div>
      <AdminSearch hotkey className={s.wideOnly} />
      <button type="button" className={s.toggle} onClick={toggle} aria-pressed={shown} title="私密作品的标题和封面" aria-label={`${label}（标题和封面）`}>
        {shown ? <Eye aria-hidden /> : <EyeOff aria-hidden />}
        <span>{label}</span>
      </button>
    </header>
  );
}
