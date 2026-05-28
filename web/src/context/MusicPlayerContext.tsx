"use client";

import { createContext, useContext, type ReactNode } from "react";
import { useMusicPlayer, type MusicPlayerState } from "@/hooks/useMusicPlayer";

const MusicPlayerContext = createContext<MusicPlayerState | null>(null);

interface MusicPlayerProviderProps {
  children: ReactNode;
}

export function MusicPlayerProvider({ children }: MusicPlayerProviderProps) {
  const player = useMusicPlayer();
  return (
    <MusicPlayerContext.Provider value={player}>
      {children}
    </MusicPlayerContext.Provider>
  );
}

export function useMusicPlayerContext() {
  const ctx = useContext(MusicPlayerContext);
  if (!ctx) {
    throw new Error(
      "useMusicPlayerContext must be used within <MusicPlayerProvider>"
    );
  }
  return ctx;
}
