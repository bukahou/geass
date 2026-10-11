"use client";

/**
 * 隐私遮罩 —— 私密区的内容默认模糊, 点一下才显示; 离开超过 10 分钟再回来重新模糊。
 * 方案决策 ⑤ (2026-09-30): iOS 用面容 ID 解锁, 浏览器没有, 于是做成遮罩。
 *
 * ⚠️⚠️ 这【不是】安全措施, 界面上如实写明 —— 它只防"旁边的人瞥到", 懂行的人绕得过去。
 *   真正的门禁在网关: 没有 content:adult 的账号拿不到任何数据 (本页外层还有 RequirePermission)。
 *   ⛔ 不要因为有了遮罩就以为可以放宽其他地方的判断。
 *
 * # "离开"怎么算
 * 页面在前台时每 30 秒记一次"最后看到的时刻" (localStorage), 切到后台时再记一次。
 * 回到前台 / 重新进入私密区时, 距最后一次超过 10 分钟 ⇒ 重新模糊。
 * ⚠️ localStorage 可能不可用 (隐私模式、被禁用) —— 读写都兜住, 读不到就当作"已离开", 默认模糊 (安全的一侧)。
 * ⚠️ 首帧总是模糊的 (服务端渲染时读不到 localStorage), 10 分钟内回来的人会看到它一闪 —— 误差方向是安全的。
 */
import { useEffect, useState, type ReactNode } from "react";
import { EyeOff } from "lucide-react";
import { useTranslations } from "next-intl";
import { cn } from "@/components/desk/cn";

const KEY = "geass:privacy-veil:last-seen";
const TTL_MS = 10 * 60 * 1000;
const HEARTBEAT_MS = 30 * 1000;

function readLastSeen(): number {
  try {
    return Number(localStorage.getItem(KEY)) || 0;
  } catch {
    return 0;
  }
}
function writeLastSeen() {
  try {
    localStorage.setItem(KEY, String(Date.now()));
  } catch {
    /* 存不了就存不了: 下次进来会是模糊的, 误差在安全的一侧 */
  }
}

export function PrivacyVeil({ children }: { children: ReactNode }) {
  const t = useTranslations("private.veil");
  const [revealed, setRevealed] = useState(false);

  // 进入时: 最近 10 分钟内看过 ⇒ 直接显示
  useEffect(() => {
    if (Date.now() - readLastSeen() < TTL_MS) setRevealed(true);
  }, []);

  // 显示期间: 心跳记录"最后看到的时刻"; 回到前台时判断是否离开太久
  useEffect(() => {
    if (!revealed) return;
    writeLastSeen();
    const beat = setInterval(() => document.visibilityState === "visible" && writeLastSeen(), HEARTBEAT_MS);
    const onVisibility = () => {
      if (document.visibilityState === "hidden") writeLastSeen();
      else if (Date.now() - readLastSeen() >= TTL_MS) setRevealed(false);
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      clearInterval(beat);
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [revealed]);

  return (
    <div className="relative">
      {/* 内容照常渲染 (取数照常进行), 只是视觉上模糊且不可交互 */}
      <div
        aria-hidden={!revealed}
        inert={!revealed}
        className={cn("transition-[filter] duration-300", !revealed && "pointer-events-none select-none blur-2xl")}
      >
        {children}
      </div>
      {!revealed && (
        <div className="absolute inset-0 z-10 flex items-start justify-center pt-24">
          <div className="flex max-w-sm flex-col items-center gap-3 rounded-card border-[0.5px] border-line bg-raised p-6 text-center shadow-lg">
            <EyeOff className="size-6 text-restricted" />
            <p className="font-serif text-section font-extrabold text-ink">{t("title")}</p>
            <p className="text-caption text-muted">{t("hint")}</p>
            <button
              type="button"
              onClick={() => setRevealed(true)}
              className="mt-1 rounded-full bg-cta-fill px-5 py-2 text-row-title font-semibold text-cta-ink"
            >
              {t("reveal")}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
