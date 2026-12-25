import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useVeil } from "./veil";

const video = (paused: boolean) => ({ paused, pause: vi.fn() });

function page(videos: ReturnType<typeof video>[], pip: unknown = null) {
  const exitPictureInPicture = vi.fn(() => Promise.resolve());
  vi.stubGlobal("window", { scrollTo: vi.fn() });
  vi.stubGlobal("document", { querySelectorAll: (q: string) => (q === "video" ? videos : []), pictureInPictureElement: pip, exitPictureInPicture });
  return { exitPictureInPicture };
}

beforeEach(() => useVeil.setState({ revealed: true }));
afterEach(() => vi.unstubAllGlobals());

it("点「遮住内容」: 遮上, 停下视频, 收起画中画", () => {
  const [playing, stopped] = [video(false), video(true)];
  const { exitPictureInPicture } = page([playing, stopped], playing);
  useVeil.getState().cover();
  expect(useVeil.getState().revealed).toBe(false);
  expect(playing.pause).toHaveBeenCalledOnce();
  expect(exitPictureInPicture).toHaveBeenCalledOnce();
});

it("没有画中画时不去收", () => {
  const { exitPictureInPicture } = page([]);
  useVeil.getState().cover();
  expect(exitPictureInPicture).not.toHaveBeenCalled();
});

it("离开太久自动遮上: 不打断正在放的", () => {
  const playing = video(false);
  const { exitPictureInPicture } = page([playing], playing);
  useVeil.getState().setRevealed(false);
  expect(playing.pause).not.toHaveBeenCalled();
  expect(exitPictureInPicture).not.toHaveBeenCalled();
});
