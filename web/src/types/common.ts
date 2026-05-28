/**
 * ========================================
 * Common Types
 * ========================================
 */

/**
 * Base API response structure
 */
export interface BaseResponse<T> {
  message: string;
  data: T;
}

/**
 * Paginated response structure
 */
export interface PageResponse<T> {
  list: T[];
  total: number;
  page: number;
  pageSize: number;
  totalPages: number;
}

/**
 * Base list request structure
 */
export interface ListRequest {
  page: number;
  pageSize: number;
}

/**
 * Search request structure
 */
export interface SearchRequest extends ListRequest {
  query: {
    keyword: string;
  };
}

/**
 * Type filter request structure
 */
export interface TypeFilterRequest extends ListRequest {
  query: {
    type: string;
  };
}

/**
 * ID request structure
 */
export interface IdRequest {
  id: number;
}
