/**
 * ========================================
 * Internationalization Types
 * ========================================
 */

export type Locale = "zh" | "ja";

export interface Translations {
  // Navigation
  nav: {
    home: string;
    anime: string;
    video: string;
    music: string;
    uraAnime: string;
    threed: string;
    favorites: string;
    history: string;
  };

  // Common
  common: {
    search: string;
    searchPlaceholder: string;
    loading: string;
    noData: string;
    error: string;
    retry: string;
    cancel: string;
    confirm: string;
    save: string;
    delete: string;
    edit: string;
    viewMore: string;
    viewAll: string;
    back: string;
  };

  // Auth
  auth: {
    login: string;
    logout: string;
    register: string;
    username: string;
    password: string;
    loginSuccess: string;
    loginFailed: string;
    logoutSuccess: string;
  };

  // Media
  media: {
    episodes: string;
    views: string;
    favorites: string;
    releaseDate: string;
    description: string;
    play: string;
    addToFavorites: string;
    removeFromFavorites: string;
    episode: string;
  };

  // Filters
  filter: {
    sortBy: string;
    latest: string;
    mostViewed: string;
    mostFavorited: string;
    type: string;
    all: string;
  };

  // Theme
  theme: {
    light: string;
    dark: string;
    system: string;
  };
}
