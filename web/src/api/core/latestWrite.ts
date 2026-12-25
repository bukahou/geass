/**
 * 同一样东西被连着改几次时怎么发请求: 同一时刻只发一个, 中间的值跳过, 最后一次说了算。
 *
 * ⛔ 不能每改一次就发一个: 几个请求同时在路上, 先发的可能后到, 服务器上留下的就是旧的那个。
 */
export interface LatestWrite<T> {
  /** 要改成这个值; 界面自己先变, 结果经回调告知 */
  want: (value: T) => void;
  /** 从别处读到了服务器上的值 (没有请求在路上时才有意义) */
  sync: (value: T) => void;
  /** 还有没写完的 */
  busy: () => boolean;
  /** 不再发后面的 (换了账号); 已经发出去的不管 */
  stop: () => void;
}

export interface LatestWriteResult<T> {
  /** 全部写完, 服务器上是这个值 */
  saved: (value: T) => void;
  /** 最后一次没写成, 该改回的值 */
  failed: (back: T, error: unknown) => void;
}

export function latestWrite<T>(initial: T, send: (value: T) => Promise<unknown>, on: LatestWriteResult<T>): LatestWrite<T> {
  let saved = initial;
  let wanted = initial;
  let running = false;
  let stopped = false;

  async function run() {
    running = true;
    // 上一次没成功时说不准服务器收没收到 (断网、超时), 所以即使改回了原来的值也要再发一次
    let unsure = false;
    while (!stopped && (wanted !== saved || unsure)) {
      const value = wanted;
      try {
        await send(value);
        saved = value;
        unsure = false;
      } catch (error) {
        unsure = true;
        if (wanted !== value) continue; // 等的时候又改过: 直接发新的
        running = false;
        wanted = saved;
        if (!stopped) on.failed(saved, error);
        return;
      }
    }
    running = false;
    if (!stopped) on.saved(saved);
  }

  return {
    want(value) {
      wanted = value;
      if (!running && value !== saved) void run();
    },
    sync(value) {
      if (running) return;
      saved = value;
      wanted = value;
    },
    busy: () => running,
    stop() {
      stopped = true;
    },
  };
}
