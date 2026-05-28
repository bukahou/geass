"use client";

import { useEffect, useRef, useState, useCallback } from "react";
import type { Track, Album } from "@/types/media";
import { buildAudioUrl } from "@/utils/media-url";

export type PlayMode = "sequential" | "shuffle" | "repeat-one" | "repeat-all";

/**
 * Music Player Hook
 * Provides a global audio player instance with playlist management
 */
export function useMusicPlayer(initialList: Track[] = []) {
  // State
  const [playlist, setPlaylist] = useState<Track[]>(initialList);
  const [currentIndex, setCurrentIndex] = useState(0);
  const [isPlaying, setIsPlaying] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [playMode, setPlayMode] = useState<PlayMode>("sequential");

  const audioRef = useRef<HTMLAudioElement | null>(null);

  // Use refs to avoid stale closures in event handlers
  const playlistRef = useRef(playlist);
  const currentIndexRef = useRef(currentIndex);
  const playModeRef = useRef(playMode);

  // Keep refs in sync
  useEffect(() => { playlistRef.current = playlist; }, [playlist]);
  useEffect(() => { currentIndexRef.current = currentIndex; }, [currentIndex]);
  useEffect(() => { playModeRef.current = playMode; }, [playMode]);

  // Next track logic (used by event handler)
  const goToNextTrack = useCallback(() => {
    const list = playlistRef.current;
    const idx = currentIndexRef.current;
    const mode = playModeRef.current;

    if (list.length === 0) return;

    switch (mode) {
      case "repeat-one":
        // Replay current track
        const audio = audioRef.current;
        if (audio) {
          audio.currentTime = 0;
          audio.play().catch(() => {});
        }
        break;
      case "shuffle":
        // Random next (avoid same track if possible)
        let randomIdx = Math.floor(Math.random() * list.length);
        if (list.length > 1 && randomIdx === idx) {
          randomIdx = (randomIdx + 1) % list.length;
        }
        setCurrentIndex(randomIdx);
        setIsPlaying(true);
        break;
      case "repeat-all":
        // Loop back to start
        setCurrentIndex((idx + 1) % list.length);
        setIsPlaying(true);
        break;
      case "sequential":
      default:
        // Stop at end of playlist
        if (idx < list.length - 1) {
          setCurrentIndex(idx + 1);
          setIsPlaying(true);
        } else {
          setIsPlaying(false);
        }
        break;
    }
  }, []);

  // Initialize audio instance (client-side only)
  useEffect(() => {
    if (typeof window === "undefined") return;

    // Global shared Audio instance
    if (!(window as any).__GLOBAL_AUDIO__) {
      (window as any).__GLOBAL_AUDIO__ = new Audio();
      (window as any).__GLOBAL_AUDIO__.preload = "auto";
    }

    const globalAudio = (window as any).__GLOBAL_AUDIO__ as HTMLAudioElement;
    audioRef.current = globalAudio;

    // Event handlers
    const handleEnded = () => goToNextTrack();
    const handleTimeUpdate = () => setCurrentTime(globalAudio.currentTime);
    const handleLoaded = () => setDuration(globalAudio.duration || 0);

    globalAudio.addEventListener("ended", handleEnded);
    globalAudio.addEventListener("timeupdate", handleTimeUpdate);
    globalAudio.addEventListener("loadedmetadata", handleLoaded);

    return () => {
      globalAudio.removeEventListener("ended", handleEnded);
      globalAudio.removeEventListener("timeupdate", handleTimeUpdate);
      globalAudio.removeEventListener("loadedmetadata", handleLoaded);
    };
  }, [goToNextTrack]);

  const audio = audioRef.current;
  const currentTrack = playlist[currentIndex] || null;

  // Playback control effect
  useEffect(() => {
    if (!audio || !currentTrack) return;

    // Build audio source URL
    let src = currentTrack.filePath;
    if (!src.startsWith("http") && !src.startsWith("https")) {
      src = buildAudioUrl(src);
    }

    if (audio.src !== src) audio.src = src;

    // Auto play
    if (isPlaying) {
      audio
        .play()
        .catch((err) =>
          console.warn("Auto-play blocked, user interaction needed:", err.message)
        );
    } else {
      audio.pause();
    }
  }, [currentTrack, isPlaying, audio]);

  // Control functions
  const togglePlay = useCallback(() => {
    if (!audio) return;
    if (isPlaying) {
      audio.pause();
      setIsPlaying(false);
    } else {
      audio
        .play()
        .then(() => setIsPlaying(true))
        .catch((err) =>
          console.warn("Playback failed (browser blocked):", err.message)
        );
    }
  }, [audio, isPlaying]);

  const nextTrack = useCallback(() => {
    if (playlist.length === 0) return;

    if (playMode === "shuffle") {
      let randomIdx = Math.floor(Math.random() * playlist.length);
      if (playlist.length > 1 && randomIdx === currentIndex) {
        randomIdx = (randomIdx + 1) % playlist.length;
      }
      setCurrentIndex(randomIdx);
    } else {
      setCurrentIndex((i) => (i + 1) % playlist.length);
    }
    setIsPlaying(true);
  }, [playlist.length, playMode, currentIndex]);

  const prevTrack = useCallback(() => {
    if (playlist.length === 0) return;

    if (playMode === "shuffle") {
      let randomIdx = Math.floor(Math.random() * playlist.length);
      if (playlist.length > 1 && randomIdx === currentIndex) {
        randomIdx = (randomIdx + 1) % playlist.length;
      }
      setCurrentIndex(randomIdx);
    } else {
      setCurrentIndex((i) => (i - 1 + playlist.length) % playlist.length);
    }
    setIsPlaying(true);
  }, [playlist.length, playMode, currentIndex]);

  const seek = useCallback((value: number) => {
    const a = audioRef.current;
    if (!a || !duration) return;
    const newTime = Math.min(Math.max(value, 0), duration);
    a.currentTime = newTime;
    setCurrentTime(newTime);
  }, [duration]);

  // Play mode toggle
  const togglePlayMode = useCallback(() => {
    setPlayMode((mode) => {
      switch (mode) {
        case "sequential": return "repeat-all";
        case "repeat-all": return "repeat-one";
        case "repeat-one": return "shuffle";
        case "shuffle": return "sequential";
        default: return "sequential";
      }
    });
  }, []);

  // Playlist control
  const setTrack = useCallback((track: Track) => {
    const index = playlist.findIndex((t) => t.id === track.id);
    if (index !== -1) {
      setCurrentIndex(index);
      setIsPlaying(true);
    }
  }, [playlist]);

  const playSingle = useCallback((track: Track) => {
    setPlaylist([track]);
    setCurrentIndex(0);
    setIsPlaying(true);
  }, []);

  const playFromList = useCallback((tracks: Track[], startIndex = 0) => {
    if (!tracks || tracks.length === 0) return;
    setPlaylist(tracks);
    setCurrentIndex(startIndex);
    setIsPlaying(true);
  }, []);

  // Load playlist without auto-playing
  const loadPlaylist = useCallback((tracks: Track[], startIndex = 0) => {
    if (!tracks || tracks.length === 0) return;
    setPlaylist(tracks);
    setCurrentIndex(startIndex);
    // Don't auto-play
  }, []);

  const addToPlaylist = useCallback((track: Track) => {
    setPlaylist((prev) => {
      if (prev.some((t) => t.id === track.id)) return prev;
      return [...prev, track];
    });
  }, []);

  const removeFromPlaylist = useCallback((trackId: number) => {
    setPlaylist((prev) => prev.filter((t) => t.id !== trackId));
  }, []);

  const clearPlaylist = useCallback(() => {
    setPlaylist([]);
    setCurrentIndex(0);
    setIsPlaying(false);
    if (audio) {
      audio.pause();
      audio.src = "";
    }
  }, [audio]);

  return {
    // State
    currentTrack,
    playlist,
    currentIndex,
    isPlaying,
    currentTime,
    duration,
    playMode,
    // Controls
    togglePlay,
    nextTrack,
    prevTrack,
    seek,
    togglePlayMode,
    // Playlist
    setTrack,
    playSingle,
    playFromList,
    loadPlaylist,
    addToPlaylist,
    removeFromPlaylist,
    clearPlaylist,
  };
}

export type MusicPlayerState = ReturnType<typeof useMusicPlayer>;
