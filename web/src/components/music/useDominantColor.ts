"use client";

/**
 * 从封面图取主色调 (canvas 采样), 供全屏播放器做氛围渐变背景。
 * CORS / 加载失败一律回退默认深灰蓝。
 */
import { useState, useEffect } from "react";

export interface DominantColors {
  primary: string;
  mid: string;
  dark: string;
}

const FALLBACK: DominantColors = {
  primary: "rgb(60, 60, 80)",
  mid: "rgb(40, 40, 55)",
  dark: "rgb(15, 15, 20)",
};

export function useDominantColor(imageUrl: string): DominantColors {
  const [colors, setColors] = useState<DominantColors>(FALLBACK);

  useEffect(() => {
    if (!imageUrl || imageUrl === "/placeholder.svg") {
      setColors(FALLBACK);
      return;
    }

    const img = document.createElement("img");
    img.crossOrigin = "anonymous";
    img.src = imageUrl;

    img.onload = () => {
      try {
        const canvas = document.createElement("canvas");
        const ctx = canvas.getContext("2d");
        if (!ctx) return;

        // 缩到 50x50 采样 (性能)
        canvas.width = 50;
        canvas.height = 50;
        ctx.drawImage(img, 0, 0, 50, 50);

        const data = ctx.getImageData(0, 0, 50, 50).data;
        let r = 0, g = 0, b = 0, count = 0;
        for (let i = 0; i < data.length; i += 16) {
          r += data[i];
          g += data[i + 1];
          b += data[i + 2];
          count++;
        }
        if (count > 0) {
          r = Math.floor(r / count);
          g = Math.floor(g / count);
          b = Math.floor(b / count);
          setColors({
            primary: `rgb(${r}, ${g}, ${b})`,
            mid: `rgb(${Math.floor(r * 0.5)}, ${Math.floor(g * 0.5)}, ${Math.floor(b * 0.5)})`,
            dark: `rgb(${Math.floor(r * 0.15)}, ${Math.floor(g * 0.15)}, ${Math.floor(b * 0.15)})`,
          });
        }
      } catch {
        setColors(FALLBACK);
      }
    };
    img.onerror = () => setColors(FALLBACK);
  }, [imageUrl]);

  return colors;
}
