/**
 * ========================================
 * API Configuration
 * ========================================
 */

export const apiConfig = {
  // Base URL for API requests
  // API 在独立域名 (跨域), 由 NEXT_PUBLIC_API_URL 在构建期注入 —— dev / prod 各一个镜像
  baseURL: process.env.NEXT_PUBLIC_API_URL || "https://geass-api.bukahou.com",

  // Request timeout in milliseconds
  timeout: 10000,
};
