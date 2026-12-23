"use client";

/**
 * 从一份清单里挑几个 (标签、国家): 已选的在上面, 点一下去掉; 下面可以搜, 回车选第一个。
 * ⭐ 只能从清单里挑, 搜不到就是没有, 不会新建。
 */
import { useState, type KeyboardEvent } from "react";
import { X } from "lucide-react";
import { formatCount } from "../format";
import s from "./Edit.module.css";

const SHOWN = 42;

export interface Choice<K extends string | number> {
  key: K;
  name: string;
  /** 跟在名字后面的数 (有几部) */
  count?: number;
}

interface Props<K extends string | number> {
  id: string;
  /** 「标签」「国家」 */
  what: string;
  choices: Choice<K>[];
  picked: K[];
  onToggle: (key: K) => void;
}

export function ChoicePicker<K extends string | number>({ id, what, choices, picked, onToggle }: Props<K>) {
  const [keyword, setKeyword] = useState("");
  const q = keyword.trim().toLowerCase();
  const pool = choices.filter((c) => !picked.includes(c.key) && c.name.toLowerCase().includes(q));
  const add = (key: K) => {
    onToggle(key);
    setKeyword("");
  };
  const onKey = (e: KeyboardEvent) => {
    // 正在用输入法选字时的回车不算
    if (e.key !== "Enter" || e.nativeEvent.isComposing || e.metaKey || e.ctrlKey) return;
    e.preventDefault();
    if (q && pool.length > 0) add(pool[0].key);
  };
  return (
    <div className={s.picker}>
      <div className={s.picked}>
        {picked.map((key) => {
          const name = choices.find((c) => c.key === key)?.name ?? String(key);
          return (
            <button key={key} type="button" className={s.pickedChip} aria-label={`去掉 ${name}`} onClick={() => onToggle(key)}>
              {name}
              <X aria-hidden />
            </button>
          );
        })}
        {picked.length === 0 && <span className={s.hint}>还没有选</span>}
      </div>
      <input id={id} className={s.input} value={keyword} onChange={(e) => setKeyword(e.target.value)} onKeyDown={onKey} placeholder={`搜${what}，回车选第一个`} autoComplete="off" enterKeyHint="done" />
      <div className={s.pool}>
        {pool.slice(0, SHOWN).map((c) => (
          <button key={c.key} type="button" className={s.poolChip} onClick={() => add(c.key)}>
            {c.name}
            {c.count !== undefined && <small>{formatCount(c.count)}</small>}
          </button>
        ))}
        {pool.length > SHOWN && <span className={s.hint}>还有 {formatCount(pool.length - SHOWN)} 个，搜一下</span>}
        {pool.length === 0 && <span className={s.hint}>{q ? `没有「${keyword.trim()}」` : "没有可选的"}</span>}
      </div>
    </div>
  );
}
