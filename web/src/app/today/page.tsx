import { redirect } from "next/navigation";

/**
 * 旧的「今天一部」页 —— 已并入首页主打位 (今日一影) 与音乐的今日一专。
 * ⭐ 留一个跳转, 旧书签与旧链接仍能用 (用户 2026-11-30 裁定)。
 */
export default function Page() {
  redirect("/");
}
