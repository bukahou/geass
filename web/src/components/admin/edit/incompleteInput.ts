/**
 * 日期只填了一半时, 浏览器给的值是空的 —— 照存就成了「没改」或「清空」。保存前先找出这样的输入框, 焦点放过去, 返回它的叫法; 都写完整了是 null。
 */
export function focusIncompleteInput(form: HTMLElement | null): string | null {
  for (const input of form?.querySelectorAll("input") ?? []) {
    if (!input.validity.badInput) continue;
    input.focus();
    return input.labels?.[0]?.firstChild?.textContent ?? "有一项";
  }
  return null;
}
