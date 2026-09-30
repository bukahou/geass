import { clsx, type ClassValue } from "clsx";

/** 拼 className —— 只是 clsx 的别名, 让组件里的写法短一点。 */
export function cn(...inputs: ClassValue[]): string {
  return clsx(inputs);
}
