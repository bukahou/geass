"use client";

/**
 * 透明顶栏 (腾讯视频式): logo + 居中搜索 pill + 右侧 语言/主题/用户区。
 * 顶部时透明 (顶缘渐变浮在 Hero 上), 滚动后切实底 + 毛玻璃。
 * 移动端 (lg 以下) 左侧汉堡开抽屉, 复用 SideNav 的 NavItemList。
 */
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState, useEffect, useRef, useCallback } from "react";
import { Play, Search, Menu, X, LogOut, User, Users, Heart, Clock } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { LanguageSwitcher } from "./LanguageSwitcher";
import { NavItemList } from "./SideNav";
import { LoginModal, RegisterModal } from "@/components/auth";
import { useAuthStore , useHasPermission } from "@/store/authStore";
import { useSearchOverlayStore } from "@/store/searchOverlayStore";

export function TopBar() {
  const router = useRouter();
  const locale = useLocale();
  const zh = locale === "zh";
  const tAuth = useTranslations("auth");
  const { isAuthenticated, user, logout } = useAuthStore();
  const hasUserManage = useHasPermission("user:manage");

  const [scrolled, setScrolled] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [userMenuOpen, setUserMenuOpen] = useState(false);
  const [showLogin, setShowLogin] = useState(false);
  const [showRegister, setShowRegister] = useState(false);
  const [keyword, setKeyword] = useState("");
  const userMenuRef = useRef<HTMLDivElement>(null);

  // 滚动切实底
  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 40);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  // 点击外部关闭用户菜单
  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (userMenuRef.current && !userMenuRef.current.contains(e.target as Node)) {
        setUserMenuOpen(false);
      }
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, []);

  // 独立 /search 页已下线: 搜索统一走全局覆盖层 (回车带关键词打开, 并清空顶栏输入)
  const openSearch = useSearchOverlayStore((s) => s.openSearch);
  const submitSearch = useCallback(() => {
    const q = keyword.trim();
    if (q) {
      openSearch(q);
      setKeyword("");
    }
  }, [keyword, openSearch]);

  const handleLogout = useCallback(() => {
    logout();
    setUserMenuOpen(false);
    router.push("/");
  }, [logout, router]);

  return (
    <>
      <header
        className={`fixed top-0 left-0 right-0 z-50 h-16 flex items-center gap-4 px-4 lg:px-6 transition-colors duration-300
          ${scrolled ? "bg-neutral-950/90 backdrop-blur border-b border-white/10" : "bg-gradient-to-b from-black/70 to-transparent"}`}
      >
        {/* 汉堡 (移动端) */}
        <button className="lg:hidden text-white" onClick={() => setDrawerOpen(true)} aria-label="menu">
          <Menu className="w-6 h-6" />
        </button>

        {/* Logo */}
        <Link href="/" className="flex items-center gap-2 shrink-0">
          <span className="w-8 h-8 rounded-lg bg-gradient-to-br from-violet-500 to-fuchsia-500 flex items-center justify-center">
            <Play className="w-4 h-4 text-white fill-white" />
          </span>
          <span className="text-lg font-bold text-white tracking-wide">Geass</span>
        </Link>

        {/* 居中搜索 pill */}
        <div className="flex-1 flex justify-center">
          <div className="hidden sm:flex items-center gap-2 w-full max-w-md h-10 px-4 rounded-full bg-white/10 border border-white/15 focus-within:bg-neutral-900/80 focus-within:border-violet-400/70 transition-all">
            <input
              type="text"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && submitSearch()}
              placeholder={zh ? "搜索动漫、影视剧..." : "アニメ、ドラマを検索..."}
              className="flex-1 bg-transparent text-sm text-white placeholder-white/40 focus:outline-none"
            />
            <button onClick={submitSearch} aria-label="search">
              <Search className="w-4 h-4 text-white/60 hover:text-white" />
            </button>
          </div>
        </div>

        {/* 右侧: 收藏/历史/语言/主题/用户 (收藏历史按腾讯式放顶栏图标区) */}
        <div className="flex items-center gap-2 shrink-0">
          <IconLink href="/favorites" label={zh ? "收藏" : "お気に入り"} icon={<Heart className="w-5 h-5" />} />
          <IconLink href="/history" label={zh ? "历史" : "履歴"} icon={<Clock className="w-5 h-5" />} />
          <LanguageSwitcher />
          {isAuthenticated && user ? (
            <div className="relative" ref={userMenuRef}>
              <button
                onClick={() => setUserMenuOpen((v) => !v)}
                className="w-9 h-9 rounded-full bg-gradient-to-br from-violet-500 to-fuchsia-500 text-white text-sm font-bold flex items-center justify-center"
              >
                {(user.name || user.username).charAt(0).toUpperCase()}
              </button>
              {userMenuOpen && (
                <div className="absolute right-0 mt-2 w-44 py-1 rounded-xl bg-neutral-900 border border-white/10 shadow-xl">
                  <MenuLink href="/profile" icon={<User className="w-4 h-4" />} label={zh ? "个人中心" : "プロフィール"} onClick={() => setUserMenuOpen(false)} />
                  <MenuLink href="/favorites" icon={<Heart className="w-4 h-4" />} label={zh ? "我的收藏" : "お気に入り"} onClick={() => setUserMenuOpen(false)} />
                  <MenuLink href="/history" icon={<Clock className="w-4 h-4" />} label={zh ? "观看历史" : "視聴履歴"} onClick={() => setUserMenuOpen(false)} />
                  {/* ⚠️ 渲染判断, 非门禁 */}
                  {hasUserManage && (
                    <MenuLink href="/profile/users" icon={<Users className="w-4 h-4" />} label={zh ? "人员管理" : "ユーザー管理"} onClick={() => setUserMenuOpen(false)} />
                  )}
                  <button
                    onClick={handleLogout}
                    className="w-full flex items-center gap-2.5 px-4 py-2.5 text-sm text-red-400 hover:bg-white/5"
                  >
                    <LogOut className="w-4 h-4" />
                    {tAuth("logout")}
                  </button>
                </div>
              )}
            </div>
          ) : (
            <button
              onClick={() => setShowLogin(true)}
              className="px-4 h-9 rounded-full bg-violet-600 hover:bg-violet-500 text-white text-sm transition-colors"
            >
              {tAuth("login")}
            </button>
          )}
        </div>
      </header>

      {/* 移动端抽屉 */}
      {drawerOpen && (
        <div className="lg:hidden fixed inset-0 z-[60]">
          <div className="absolute inset-0 bg-black/60" onClick={() => setDrawerOpen(false)} />
          <div className="absolute left-0 top-0 bottom-0 w-60 bg-neutral-950 border-r border-white/10 p-3 pt-5">
            <button className="mb-4 ml-2 text-white/70" onClick={() => setDrawerOpen(false)} aria-label="close">
              <X className="w-5 h-5" />
            </button>
            <NavItemList onNavigate={() => setDrawerOpen(false)} />
          </div>
        </div>
      )}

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

function MenuLink({
  href, icon, label, onClick,
}: { href: string; icon: React.ReactNode; label: string; onClick: () => void }) {
  return (
    <Link
      href={href}
      onClick={onClick}
      className="flex items-center gap-2.5 px-4 py-2.5 text-sm text-white/80 hover:bg-white/5 hover:text-white"
    >
      {icon}
      {label}
    </Link>
  );
}

/** 顶栏图标链接 (收藏/历史; 移动端隐藏, 入口在用户下拉) */
function IconLink({ href, label, icon }: { href: string; label: string; icon: React.ReactNode }) {
  return (
    <Link
      href={href}
      title={label}
      className="hidden sm:flex w-9 h-9 items-center justify-center rounded-full text-white/70 hover:text-white hover:bg-white/10 transition-colors"
    >
      {icon}
    </Link>
  );
}
