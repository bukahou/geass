"use client";

import {
  useRef,
  useEffect,
  forwardRef,
  useImperativeHandle,
} from "react";
import Hls from "hls.js";
import "plyr/dist/plyr.css";

export interface VideoPlayerProps {
  src: string;
  poster?: string;
  title?: string;
  autoPlay?: boolean;
  onEnded?: () => void;
  onError?: (error: Error) => void;
  onTimeUpdate?: (currentTime: number, duration: number) => void;
  onLoadedData?: () => void;
  className?: string;
}

export interface VideoPlayerRef {
  play: () => void;
  pause: () => void;
  seek: (time: number) => void;
  setVolume: (volume: number) => void;
  toggleFullscreen: () => void;
  getCurrentTime: () => number;
  getDuration: () => number;
}

export const VideoPlayer = forwardRef<VideoPlayerRef, VideoPlayerProps>(
  (
    {
      src,
      poster,
      autoPlay = false,
      onEnded,
      onError,
      onTimeUpdate,
      onLoadedData,
      className = "",
    },
    ref
  ) => {
    const videoRef = useRef<HTMLVideoElement>(null);
    const hlsRef = useRef<Hls | null>(null);
    const plyrRef = useRef<any>(null);

    // 暴露方法给父组件
    useImperativeHandle(ref, () => ({
      play: () => plyrRef.current?.play(),
      pause: () => plyrRef.current?.pause(),
      seek: (time: number) => {
        if (plyrRef.current) {
          plyrRef.current.currentTime = time;
        }
      },
      setVolume: (vol: number) => {
        if (plyrRef.current) {
          plyrRef.current.volume = vol;
        }
      },
      toggleFullscreen: () => plyrRef.current?.fullscreen?.toggle(),
      getCurrentTime: () => plyrRef.current?.currentTime || 0,
      getDuration: () => plyrRef.current?.duration || 0,
    }));

    // 初始化 HLS + Plyr
    useEffect(() => {
      const video = videoRef.current;
      if (!video || !src) return;

      let destroyed = false;

      // 清理旧实例
      if (hlsRef.current) {
        hlsRef.current.destroy();
        hlsRef.current = null;
      }
      if (plyrRef.current) {
        plyrRef.current.destroy();
        plyrRef.current = null;
      }

      const initPlyr = async () => {
        if (destroyed) return;

        const { default: Plyr } = await import("plyr");

        if (destroyed) return;

        const player = new Plyr(video, {
          controls: [
            "play-large",
            "play",
            "progress",
            "current-time",
            "duration",
            "mute",
            "volume",
            "settings",
            "pip",
            "fullscreen",
          ],
          settings: ["speed"],
          speed: {
            selected: 1,
            options: [0.5, 0.75, 1, 1.25, 1.5, 2],
          },
          keyboard: { focused: true, global: true },
          tooltips: { controls: true, seek: true },
          autoplay: autoPlay,
        });

        plyrRef.current = player;

        // 绑定事件
        player.on("ended", () => onEnded?.());
        player.on("loadeddata", () => onLoadedData?.());
        player.on("timeupdate", () => {
          onTimeUpdate?.(player.currentTime, player.duration);
        });
        player.on("error", () => {
          onError?.(new Error("播放错误"));
        });
      };

      const isHls = src.endsWith(".m3u8");

      if (isHls && Hls.isSupported()) {
        const hls = new Hls({
          enableWorker: true,
          lowLatencyMode: true,
        });

        hls.loadSource(src);
        hls.attachMedia(video);

        hls.on(Hls.Events.MANIFEST_PARSED, () => {
          initPlyr();
        });

        hls.on(Hls.Events.ERROR, (_, data) => {
          if (data.fatal) {
            onError?.(new Error(data.type));
          }
        });

        hlsRef.current = hls;
      } else if (
        isHls &&
        video.canPlayType("application/vnd.apple.mpegurl")
      ) {
        // Safari 原生 HLS 支持
        video.src = src;
        initPlyr();
      } else if (!isHls) {
        // 普通视频文件
        video.src = src;
        initPlyr();
      } else {
        onError?.(new Error("HLS not supported"));
      }

      return () => {
        destroyed = true;
        if (hlsRef.current) {
          hlsRef.current.destroy();
          hlsRef.current = null;
        }
        if (plyrRef.current) {
          plyrRef.current.destroy();
          plyrRef.current = null;
        }
      };
      // 事件回调不加入依赖，避免 src 未变时重新初始化播放器
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [src]);

    return (
      <div className={`relative bg-black overflow-hidden ${className}`}>
        <style jsx global>{`
          .plyr {
            width: 100%;
            height: 100%;
          }
          .plyr video {
            object-fit: contain;
          }
        `}</style>
        <video
          ref={videoRef}
          poster={poster}
          playsInline
          crossOrigin="anonymous"
        />
      </div>
    );
  }
);

VideoPlayer.displayName = "VideoPlayer";

export default VideoPlayer;
