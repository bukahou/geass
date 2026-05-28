"use client";

import Link from "next/link";
import { Film, Video, Music, ArrowRight, PlayCircle, Tv } from "lucide-react";
import { useTranslations, useLocale } from "next-intl";
import { useHasRole } from "@/store/authStore";

// 基础分类
const baseCategories = [
  {
    href: "/anime",
    icon: Film,
    key: "anime" as const,
    color: "from-violet-400/90 to-fuchsia-400/90",
  },
  {
    href: "/drama",
    icon: Tv,
    key: "drama" as const,
    color: "from-orange-400/90 to-red-400/90",
  },
  {
    href: "/music",
    icon: Music,
    key: "music" as const,
    color: "from-teal-400/90 to-emerald-400/90",
  },
];

// 成人内容分类 (需要 role >= 2)
const adultCategories = [
  {
    href: "/av",
    icon: Video,
    key: "av" as const,
    color: "from-sky-400/90 to-indigo-400/90",
  },
  {
    href: "/ura-anime",
    icon: PlayCircle,
    key: "uraAnime" as const,
    color: "from-rose-400/90 to-amber-400/90",
  },
];

export default function HomePage() {
  const locale = useLocale();
  const tNav = useTranslations("nav");
  const tCommon = useTranslations("common");
  const tHome = useTranslations("home");
  const hasAdultAccess = useHasRole(2);

  // 根据权限构建分类列表
  const categories = hasAdultAccess
    ? [...baseCategories, ...adultCategories]
    : baseCategories;

  // Category descriptions
  const categoryDescriptions: Record<string, Record<string, string>> = {
    anime: {
      zh: "观看最新的动漫作品",
      ja: "最新のアニメを視聴",
    },
    drama: {
      zh: "热门电视剧在线观看",
      ja: "人気ドラマをオンライン視聴",
    },
    av: {
      zh: "探索精彩视频内容",
      ja: "素晴らしい動画を探索",
    },
    music: {
      zh: "畅听海量音乐专辑",
      ja: "豊富な音楽を楽しむ",
    },
    uraAnime: {
      zh: "成人向动画内容",
      ja: "成人向けアニメ",
    },
  };

  return (
    <div className="min-h-[calc(100vh-4rem)]">
      {/* Hero Section */}
      <section className="relative py-20 px-4 overflow-hidden">
        {/* Background decoration */}
        <div className="absolute inset-0 -z-10">
          <div className="absolute top-1/4 left-1/4 w-96 h-96 bg-violet-400/15 rounded-full blur-3xl" />
          <div className="absolute bottom-1/4 right-1/4 w-96 h-96 bg-fuchsia-400/15 rounded-full blur-3xl" />
        </div>

        <div className="max-w-4xl mx-auto text-center">
          {/* Logo */}
          <div className="inline-flex items-center justify-center mb-8">
            <img
              src="/logo-512.png"
              alt="Geass"
              className="w-24 h-24 drop-shadow-lg"
            />
          </div>

          <h1 className="text-4xl sm:text-5xl md:text-6xl font-bold mb-6">
            <span className="gradient-text">Geass</span>
            <span className="text-gray-800 dark:text-gray-200">
              {" "}Media Platform
            </span>
          </h1>

          <p className="text-lg sm:text-xl text-gray-600 dark:text-gray-400 mb-10 max-w-2xl mx-auto">
            {tHome("tagline")}
          </p>

          <Link
            href="/anime"
            className="inline-flex items-center gap-2 btn-primary text-lg px-8 py-3"
          >
            {tCommon("viewMore")}
            <ArrowRight className="w-5 h-5" />
          </Link>
        </div>
      </section>

      {/* Categories Section */}
      <section className="py-16 px-4">
        <div className="max-w-6xl mx-auto">
          <h2 className="text-2xl sm:text-3xl font-bold text-center mb-12 text-gray-800 dark:text-gray-200">
            {tHome("explore")}
          </h2>

          <div className={`grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 ${hasAdultAccess ? 'xl:grid-cols-5' : ''} gap-6`}>
            {categories.map((category) => {
              const Icon = category.icon;
              return (
                <Link
                  key={category.href}
                  href={category.href}
                  className="group media-card p-6 flex flex-col items-center text-center"
                >
                  <div className={`w-16 h-16 rounded-xl bg-gradient-to-br ${category.color}
                                  flex items-center justify-center mb-4
                                  group-hover:scale-110 transition-transform duration-300`}>
                    <Icon className="w-8 h-8 text-white" />
                  </div>
                  <h3 className="text-lg font-semibold mb-2 text-gray-800 dark:text-gray-200">
                    {tNav(category.key)}
                  </h3>
                  <p className="text-sm text-gray-500 dark:text-gray-400">
                    {categoryDescriptions[category.key][locale]}
                  </p>
                </Link>
              );
            })}
          </div>
        </div>
      </section>

      {/* Features Section */}
      <section className="py-16 px-4 bg-gray-50 dark:bg-gray-900/50">
        <div className="max-w-6xl mx-auto">
          <div className="grid grid-cols-1 md:grid-cols-3 gap-8">
            <div className="text-center p-6">
              <div className="w-12 h-12 rounded-full bg-violet-100/80 dark:bg-violet-900/20
                              flex items-center justify-center mx-auto mb-4">
                <span className="text-2xl">🌍</span>
              </div>
              <h3 className="text-lg font-semibold mb-2 text-gray-800 dark:text-gray-200">
                {tHome("features.multilingual")}
              </h3>
              <p className="text-sm text-gray-500 dark:text-gray-400">
                {tHome("features.multilingualDesc")}
              </p>
            </div>

            <div className="text-center p-6">
              <div className="w-12 h-12 rounded-full bg-fuchsia-100/80 dark:bg-fuchsia-900/20
                              flex items-center justify-center mx-auto mb-4">
                <span className="text-2xl">🎨</span>
              </div>
              <h3 className="text-lg font-semibold mb-2 text-gray-800 dark:text-gray-200">
                {tHome("features.theming")}
              </h3>
              <p className="text-sm text-gray-500 dark:text-gray-400">
                {tHome("features.themingDesc")}
              </p>
            </div>

            <div className="text-center p-6">
              <div className="w-12 h-12 rounded-full bg-sky-100/80 dark:bg-sky-900/20
                              flex items-center justify-center mx-auto mb-4">
                <span className="text-2xl">📱</span>
              </div>
              <h3 className="text-lg font-semibold mb-2 text-gray-800 dark:text-gray-200">
                {tHome("features.responsive")}
              </h3>
              <p className="text-sm text-gray-500 dark:text-gray-400">
                {tHome("features.responsiveDesc")}
              </p>
            </div>
          </div>
        </div>
      </section>
    </div>
  );
}
