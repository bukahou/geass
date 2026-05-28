"use client";

import { useState, useCallback } from "react";
import { Heart } from "lucide-react";
import { useTranslations } from "next-intl";
import { useAuthStore } from "@/store/authStore";
import { useFavoriteStore, useIsFavorited } from "@/store/favoriteStore";
import { LoginModal, RegisterModal } from "@/components/auth";
import type { MediaType } from "@/api/favorites";

interface FavoriteButtonProps {
  mediaType: MediaType;
  mediaId: number;
  size?: "sm" | "md" | "lg";
  showLabel?: boolean;
  className?: string;
  onToggle?: (isFavorited: boolean) => void;
}

const sizeClasses = {
  sm: "p-1.5",
  md: "p-2",
  lg: "p-3",
};

const iconSizes = {
  sm: "w-4 h-4",
  md: "w-5 h-5",
  lg: "w-6 h-6",
};

export function FavoriteButton({
  mediaType,
  mediaId,
  size = "md",
  showLabel = false,
  className = "",
  onToggle,
}: FavoriteButtonProps) {
  const t = useTranslations("favorites");
  const { isAuthenticated } = useAuthStore();
  const { toggle, isLoading } = useFavoriteStore();
  const isFavorited = useIsFavorited(mediaType, mediaId);

  const [showLoginModal, setShowLoginModal] = useState(false);
  const [showRegisterModal, setShowRegisterModal] = useState(false);

  const handleClick = useCallback(
    async (e: React.MouseEvent) => {
      e.stopPropagation();
      e.preventDefault();

      if (!isAuthenticated) {
        setShowLoginModal(true);
        return;
      }

      try {
        const newState = await toggle(mediaType, mediaId);
        onToggle?.(newState);
      } catch (error) {
        console.error("Toggle favorite failed:", error);
      }
    },
    [isAuthenticated, toggle, mediaType, mediaId, onToggle]
  );

  const handleSwitchToLogin = useCallback(() => {
    setShowRegisterModal(false);
    setShowLoginModal(true);
  }, []);

  const handleSwitchToRegister = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(true);
  }, []);

  const handleCloseModals = useCallback(() => {
    setShowLoginModal(false);
    setShowRegisterModal(false);
  }, []);

  return (
    <>
      <button
        onClick={handleClick}
        disabled={isLoading}
        className={`
          inline-flex items-center justify-center gap-2 rounded-full
          transition-all duration-200
          ${sizeClasses[size]}
          ${
            isFavorited
              ? "text-red-500 hover:text-red-600 bg-red-50 dark:bg-red-900/20 hover:bg-red-100 dark:hover:bg-red-900/30"
              : "text-gray-500 dark:text-gray-400 hover:text-red-500 dark:hover:text-red-400 bg-gray-100 dark:bg-gray-800 hover:bg-gray-200 dark:hover:bg-gray-700"
          }
          ${isLoading ? "opacity-50 cursor-not-allowed" : ""}
          ${className}
        `}
        title={isFavorited ? t("remove") : t("add")}
      >
        <Heart
          className={`${iconSizes[size]} ${isFavorited ? "fill-current" : ""} ${isLoading ? "animate-pulse" : ""}`}
        />
        {showLabel && (
          <span className="text-sm font-medium">
            {isFavorited ? t("favorited") : t("favorite")}
          </span>
        )}
      </button>

      {/* Login Modal */}
      <LoginModal
        isOpen={showLoginModal}
        onClose={handleCloseModals}
        onSwitchToRegister={handleSwitchToRegister}
      />

      {/* Register Modal */}
      <RegisterModal
        isOpen={showRegisterModal}
        onClose={handleCloseModals}
        onSwitchToLogin={handleSwitchToLogin}
      />
    </>
  );
}

export default FavoriteButton;
