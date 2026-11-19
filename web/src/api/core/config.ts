/**
 * ========================================
 * API Configuration
 * ========================================
 */

export const apiConfig = {
  // Base URL for API requests
  // API 在独立域名 (跨域), 由 NEXT_PUBLIC_API_URL 在构建期注入 —— dev / prod 各一个镜像。
  // ⛔ 不给默认值: 缺了 next.config.ts 会让构建失败 (默认值会让传参失败与成功症状相同)。
  baseURL: process.env.NEXT_PUBLIC_API_URL as string,

  // Request timeout in milliseconds
  timeout: 10000,
};
