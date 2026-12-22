"use client";

/**
 * 一个字段的输入框 —— 什么形式、有哪些选项、常用值、最多几个字都是后端给的, 这里只按形式画。
 * ⭐ 写得对不对由后端判断: 超长不截断 (截了人不一定看得见), 只在旁边写出超了多少。
 */
import type { AdminEditField } from "@/api/v2/generated/model";
import { cn } from "@/components/desk/cn";
import { formatCount } from "../format";
import { ChoicePicker } from "./ChoicePicker";
import s from "./Edit.module.css";

interface Props {
  id: string;
  field: AdminEditField;
  value: string;
  onChange: (value: string) => void;
}

const LAST_DAY = "9999-12-31"; // 不写的话 Chrome 的年份能输入六位

const splitValues = (value: string) => value.split(",").filter(Boolean);

export function FieldInput({ id, field, value, onChange }: Props) {
  const { kind, options = [], suggestions, required } = field;
  const common = { id, className: s.input, value, onChange: (e: { target: { value: string } }) => onChange(e.target.value) };
  switch (kind) {
    case "longText":
      return <textarea {...common} className={cn(s.input, s.long)} rows={5} placeholder="没有填" />;
    case "option": {
      const known = value === "" || options.some((o) => o.value === value);
      return (
        <select {...common}>
          {(!required || value === "") && <option value="">{required ? "选一个" : "没有填"}</option>}
          {!known && <option value={value}>{value}</option>}
          {options.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      );
    }
    case "optionList": {
      const picked = splitValues(value);
      const toggle = (key: string) => onChange((picked.includes(key) ? picked.filter((v) => v !== key) : [...picked, key]).join(","));
      return <ChoicePicker id={id} what={field.label} choices={options.map((o) => ({ key: o.value, name: o.label }))} picked={picked} onToggle={toggle} />;
    }
    case "date":
      return <input {...common} type="date" max={LAST_DAY} />;
    case "number":
      return <input {...common} inputMode="numeric" placeholder="没有填" autoComplete="off" />;
    default:
      return (
        <>
          <input {...common} list={suggestions ? `${id}-list` : undefined} inputMode={kind === "partialDate" ? "numeric" : undefined} placeholder="没有填" autoComplete="off" />
          {suggestions && (
            <datalist id={`${id}-list`}>
              {suggestions.map((v) => (
                <option key={v} value={v} />
              ))}
            </datalist>
          )}
        </>
      );
  }
}

/** 输入框下面的一句: 超长时说超了多少, 平时是怎么填 */
export function FieldHint({ field, value }: { field: AdminEditField; value: string }) {
  const over = field.maxLength ? [...value.trim()].length - field.maxLength : 0;
  if (over > 0) return <span className={s.over}>超了 {formatCount(over)} 个字</span>;
  return field.hint ? <span className={s.hint}>{field.hint}</span> : null;
}
