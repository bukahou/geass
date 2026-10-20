/**
 * 把一个播放地址挂到 <video> / <audio> 上 —— 视频播放器 (VideoPlayer) 与全站音频播放条 (PlayerBar) 共用。
 *
 * ⭐ 三条路:
 *   - 浏览器原生能放 HLS (Safari / iOS): 直接给 src —— ⛔ 不用 hls.js, 原生更省电、更稳
 *   - 其余浏览器的 .m3u8: 【按需】加载 hls.js (约 156 KB gz) —— 不点播放的人、Safari 用户都不下载它
 *   - 非 HLS (音乐的 mp3): 直接给 src
 *
 * ⭐ 出错恢复 (hls.js 官方推荐的做法): 网络错误重试 (最多 3 次, 间隔递增; 分片成功后计数清零),
 *   解码错误恢复一次; 仍失败才 onFatal。原生路径 (含 mp3) 的失败经元素的 error 事件 → onFatal。
 *   2026-10-20 之前两处都没有错误处理: 分片 404 或网络抖动时播放器静默卡住, 用户无从知道发生了什么。
 *
 * ⭐ 返回的清理函数会【卸掉音源】(removeAttribute src + load) —— 不卸的话元素会继续放:
 *   播放条点 ✕ 后声音不停, 就是因为队列清空时没人卸掉 <audio> 上的音源 (React 复用了同一个元素)。
 */
const HLS_MIME = "application/vnd.apple.mpegurl";
const MAX_NETWORK_RETRIES = 3;

export interface AttachStreamOptions {
  /** 音源已挂上 (hls.js 路径在异步加载之后) —— 调用方在这里决定要不要开始播放 */
  onReady?: () => void;
  /** 恢复不了的播放错误 */
  onFatal: () => void;
}

export function attachStream(el: HTMLMediaElement, src: string, { onReady, onFatal }: AttachStreamOptions): () => void {
  let disposed = false;
  let hls: { destroy: () => void } | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | undefined;

  const onNativeError = () => !disposed && onFatal();
  const isHls = /\.m3u8(\?|$)/.test(src);

  if (!isHls || el.canPlayType(HLS_MIME)) {
    el.addEventListener("error", onNativeError);
    el.src = src;
    onReady?.();
  } else {
    import("hls.js").then(({ default: Hls }) => {
      if (disposed) return;
      if (!Hls.isSupported()) {
        // 两条路都不通: 交给浏览器, 它的 error 事件会走到 onFatal
        el.addEventListener("error", onNativeError);
        el.src = src;
        onReady?.();
        return;
      }
      const h = new Hls();
      // 播放列表层面的网络错误 —— 恢复要重新 loadSource, 见下
      const playlistErrors = new Set<string>([
        Hls.ErrorDetails.MANIFEST_LOAD_ERROR,
        Hls.ErrorDetails.MANIFEST_LOAD_TIMEOUT,
        Hls.ErrorDetails.LEVEL_LOAD_ERROR,
        Hls.ErrorDetails.LEVEL_LOAD_TIMEOUT,
      ]);
      let networkRetries = 0;
      let mediaRecovered = false;
      h.on(Hls.Events.FRAG_LOADED, () => {
        networkRetries = 0; // 一次抖动恢复后, 后面的抖动重新计数
      });
      h.on(Hls.Events.ERROR, (_event, data) => {
        if (disposed || !data.fatal) return;
        if (data.type === Hls.ErrorTypes.NETWORK_ERROR && networkRetries < MAX_NETWORK_RETRIES) {
          networkRetries += 1;
          // ⚠️ 播放列表 (m3u8) 没取到时要 loadSource 重新取 —— startLoad 只会接着取视频分片,
          //   对播放列表失败不起作用: 不再报错, 也不再重试, 播放器就停在那里 (2026-10-20 dev 实测抓到)。
          const playlistFailed = playlistErrors.has(data.details);
          retryTimer = setTimeout(() => {
            if (disposed) return;
            if (playlistFailed) h.loadSource(src);
            else h.startLoad();
          }, 1000 * networkRetries);
          return;
        }
        if (data.type === Hls.ErrorTypes.MEDIA_ERROR && !mediaRecovered) {
          mediaRecovered = true;
          h.recoverMediaError();
          return;
        }
        h.destroy();
        hls = null;
        onFatal();
      });
      h.loadSource(src);
      h.attachMedia(el);
      hls = h;
      onReady?.();
    });
  }

  return () => {
    disposed = true;
    clearTimeout(retryTimer);
    // ⚠️ 先摘监听再卸音源: 卸音源本身不该被当成"播放出错"
    el.removeEventListener("error", onNativeError);
    hls?.destroy();
    // ⚠️ 不另调 pause(): 卸音源 (load) 本身就停止播放; 显式 pause() 会多发一个 pause 事件,
    //   播放条据此把「正在播放」置 false —— 换曲时下一首就不会自动开始。
    el.removeAttribute("src");
    el.load();
  };
}
