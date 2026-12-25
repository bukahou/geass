/**
 * 一个开关 (收藏 / 在追): 点下去立刻变, 存不成改回来; 连点时同一时刻只发一个请求、最后一次说了算 (api/core/latestWrite)。
 */
import { latestWrite } from "@/api/core/latestWrite";

export interface ToggleRequests {
  turnOn: () => Promise<unknown>;
  turnOff: () => Promise<unknown>;
}

export interface ToggleView {
  show: (on: boolean) => void;
  /** 全部写完, 最后是打开的 */
  turnedOn: () => void;
  failed: () => void;
}

export function createWorkToggle(initial: boolean, requests: ToggleRequests, view: ToggleView) {
  // ⭐ 点击的依据记在这里, 不看按钮画着什么: 连点两下之间按钮可能还没重画
  let on = initial;
  const write = latestWrite(initial, (value) => (value ? requests.turnOn() : requests.turnOff()), {
    saved: (value) => value && view.turnedOn(),
    failed: (back) => {
      on = back;
      view.show(back);
      view.failed();
    },
  });
  return {
    flip() {
      on = !on;
      view.show(on);
      write.want(on);
    },
    stop: write.stop,
  };
}
