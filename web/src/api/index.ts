/**
 * ========================================
 * API Exports (geass_v2)
 * ========================================
 */

// Media APIs (public)
export * from "./anime";
export * from "./drama";
export * from "./album";
export * from "./tag";

// Media APIs (requires role >= 2)
export * from "./av";
export * from "./ura-anime";

// Auth API
export * from "./auth";

// User APIs (requires authentication)
export * from "./favorites";
export * from "./history";

// Search API
export * from "./search";
