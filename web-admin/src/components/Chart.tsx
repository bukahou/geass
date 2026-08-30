"use client";
/**
 * echarts 包装 —— 统一深色底与网格样式, 页面只传 option 增量。
 * echarts 只在 useEffect 后接触 DOM, 静态导出预渲染时不执行, 无 SSR 兼容问题。
 */
import ReactECharts from "echarts-for-react";
import type { EChartsOption } from "echarts";

const BASE: EChartsOption = {
  backgroundColor: "transparent",
  textStyle: { color: "#8a93a8" },
  grid: { left: 40, right: 16, top: 32, bottom: 28 },
  tooltip: { trigger: "axis", backgroundColor: "#1b2130", borderColor: "#262d3f", textStyle: { color: "#e6e9f0" } },
};

export function Chart({ option, height = 280 }: { option: EChartsOption; height?: number }) {
  return <ReactECharts option={{ ...BASE, ...option }} style={{ height }} notMerge />;
}
