"use client";

/**
 * 个人页统计行: 收藏 / 历史 总数 (对齐 iOS 个人页统计卡)。
 * 各取 pageSize=1 的分页拿 total, 点击跳对应列表页。
 */
import Link from "next/link";
import { useEffect, useState } from "react";
import { Heart, Clock } from "lucide-react";
import { useLocale } from "next-intl";
import { listFavorites } from "@/api/favorites";
import { getHistoryList } from "@/api/history";

export function ProfileStatsRow() {
  const locale = useLocale();
  const zh = locale === "zh";
  const [favoriteTotal, setFavoriteTotal] = useState<number | null>(null);
  const [historyTotal, setHistoryTotal] = useState<number | null>(null);

  useEffect(() => {
    listFavorites({ page: 1, pageSize: 1 })
      .then((p) => setFavoriteTotal(p.total ?? 0))
      .catch(() => setFavoriteTotal(null));
    getHistoryList({ page: 1, pageSize: 1 })
      .then((p) => setHistoryTotal(p.total ?? 0))
      .catch(() => setHistoryTotal(null));
  }, []);

  return (
    <div className="grid grid-cols-2 gap-4">
      <StatCard
        href="/favorites"
        icon={<Heart className="w-5 h-5 text-red-400" />}
        label={zh ? "收藏" : "お気に入り"}
        value={favoriteTotal}
      />
      <StatCard
        href="/history"
        icon={<Clock className="w-5 h-5 text-violet-400" />}
        label={zh ? "观看历史" : "履歴"}
        value={historyTotal}
      />
    </div>
  );
}

function StatCard({
  href,
  icon,
  label,
  value,
}: {
  href: string;
  icon: React.ReactNode;
  label: string;
  value: number | null;
}) {
  return (
    <Link
      href={href}
      className="flex items-center gap-3 p-4 rounded-xl bg-gray-100 dark:bg-gray-700/50
                 hover:bg-gray-200 dark:hover:bg-gray-700 transition-colors"
    >
      {icon}
      <div>
        <p className="text-xl font-bold text-gray-800 dark:text-gray-100">
          {value === null ? "—" : value}
        </p>
        <p className="text-xs text-gray-500 dark:text-gray-400">{label}</p>
      </div>
    </Link>
  );
}
