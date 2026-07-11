"use client";

/**
 * 移动端底部 tab 栏 (≈ iOS AppSection: 视频/音频/检索/我的)。
 * 仅 <lg 显示 (lg+ 由左侧 SideNav 承担导航); 底部贴边 + safe-area 让位。
 * 「检索」不是路由, 打开全局搜索覆盖层 (对齐 iOS 检索 tab 语义)。
 * 未登录点「我的」弹登录框 (profile 页对未登录是重定向首页, 直接跳会闪退回来)。
 */
import { useState } from "react";
import { usePathname, useRouter } from "next/navigation";
import { Play, Music, Search, User } from "lucide-react";
import { useLocale } from "next-intl";
import { useSearchOverlayStore } from "@/store/searchOverlayStore";
import { useAuthStore } from "@/store/authStore";
import { LoginModal, RegisterModal } from "@/components/auth";

export function MobileTabBar() {
  // trailingSlash 模式下生产 pathname 带尾斜杠 — 归一化再比较
  const pathname = (usePathname().replace(/\/$/, "") || "/");
  const router = useRouter();
  const locale = useLocale();
  const zh = locale === "zh";
  const { isOpen: searchOpen, openSearch, closeSearch } = useSearchOverlayStore();
  const { isAuthenticated } = useAuthStore();
  const [showLogin, setShowLogin] = useState(false);
  const [showRegister, setShowRegister] = useState(false);

  // 视频 tab 选中 = 首页与全部视频资源页 (音乐/个人域之外都算视频域)
  const isMusic = pathname === "/music";
  const isProfile = pathname.startsWith("/profile") || pathname === "/favorites" || pathname === "/history";
  const isVideo = !isMusic && !isProfile;

  return (
    <>
      <nav
        className="lg:hidden fixed bottom-0 left-0 right-0 z-40
                   bg-neutral-950/90 backdrop-blur-md border-t border-white/10
                   pb-[env(safe-area-inset-bottom)]"
      >
        <div className="flex h-14">
          <TabItem
            label={zh ? "视频" : "ビデオ"}
            icon={<Play className="w-5 h-5" />}
            active={isVideo && !searchOpen}
            onClick={() => {
              closeSearch();
              router.push("/");
            }}
          />
          <TabItem
            label={zh ? "音乐" : "音楽"}
            icon={<Music className="w-5 h-5" />}
            active={isMusic && !searchOpen}
            onClick={() => {
              closeSearch();
              router.push("/music");
            }}
          />
          <TabItem
            label={zh ? "检索" : "検索"}
            icon={<Search className="w-5 h-5" />}
            active={searchOpen}
            onClick={() => openSearch()}
          />
          <TabItem
            label={zh ? "我的" : "マイ"}
            icon={<User className="w-5 h-5" />}
            active={isProfile && !searchOpen}
            onClick={() => {
              closeSearch();
              if (isAuthenticated) {
                router.push("/profile");
              } else {
                setShowLogin(true);
              }
            }}
          />
        </div>
      </nav>

      <LoginModal
        isOpen={showLogin}
        onClose={() => setShowLogin(false)}
        onSwitchToRegister={() => {
          setShowLogin(false);
          setShowRegister(true);
        }}
      />
      <RegisterModal
        isOpen={showRegister}
        onClose={() => setShowRegister(false)}
        onSwitchToLogin={() => {
          setShowRegister(false);
          setShowLogin(true);
        }}
      />
    </>
  );
}

function TabItem({
  label,
  icon,
  active,
  onClick,
}: {
  label: string;
  icon: React.ReactNode;
  active: boolean;
  onClick: () => void;
}) {
  return (
    <button
      onClick={onClick}
      className={`flex-1 flex flex-col items-center justify-center gap-0.5 transition-colors
        ${active ? "text-violet-400" : "text-white/55"}`}
    >
      {icon}
      <span className="text-[10px] leading-none">{label}</span>
    </button>
  );
}
