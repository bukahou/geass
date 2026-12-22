/** 相对时间 (「昨天 09:05」), 鼠标停上去是完整时刻 */
import { momentText, whenText } from "./format";

export function When({ at, now }: { at: string; now: string }) {
  return (
    <time dateTime={at} title={momentText(at)}>
      {whenText(at, now)}
    </time>
  );
}
