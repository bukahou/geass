import { SearchPage } from "@/components/search/SearchPage";

/** 私密搜索 —— 挂在 /private 下: 私密区的权限判断与隐私遮罩自动生效 (见 private/layout.tsx) */
export default function Page() {
  return <SearchPage domain="private" />;
}
