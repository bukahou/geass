/**
 * ========================================
 * API Configuration
 * ========================================
 */

export const apiConfig = {
  // Base URL for API requests
  // CF Pages 静态部署直接走绝对域名 (跨域)，由 NEXT_PUBLIC_API_URL build-time 注入
  baseURL: process.env.NEXT_PUBLIC_API_URL || "https://geass-api.bukahou.com",

  // Request timeout in milliseconds
  timeout: 10000,
};
