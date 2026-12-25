"use client";

/** 面板最下面的「新建片单」: 起个名字, 建好就把这部作品放进去。 */
import { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/desk";
import { toast } from "@/store/toastStore";
import { COLLECTION_NAME_MAX, nameLength, nameProblem, trimName } from "./collectionName";
import type { CreateOutcome } from "./workCollections";
import s from "./CollectPanel.module.css";
import n from "./NameField.module.css";

interface QuickCreateProps {
  create: (name: string) => Promise<CreateOutcome>;
  /** 一张片单都没有时没有「取消」 */
  onCancel?: () => void;
  /** 片单建好了 (作品加没加进去看 outcome) */
  onMade: (outcome: "added" | "createdOnly", name: string) => void;
}

export function QuickCreate({ create, onCancel, onMade }: QuickCreateProps) {
  const t = useTranslations("collect");
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState("");
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => input.current?.focus({ preventScroll: true }), []);
  const problem = nameProblem(name);

  async function submit() {
    if (problem || busy) return;
    const wanted = trimName(name);
    setBusy(true);
    setFailure("");
    const outcome = await create(wanted);
    setBusy(false);
    // 等的时候面板关掉了: 输入框已经不在, 改用轻提示说
    if (outcome === "failed") return input.current ? setFailure(t("createFailed")) : toast(t("createFailed"));
    onMade(outcome, wanted);
  }

  return (
    <form
      className={s.make}
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <input ref={input} className={n.input} value={name} onChange={(e) => setName(e.target.value)} placeholder={t("name")} aria-label={t("name")} aria-invalid={problem === "tooLong"} />
      {problem === "tooLong" && (
        <p className={n.problem} role="alert">
          {t("tooLong", { n: nameLength(trimName(name)), max: COLLECTION_NAME_MAX })}
        </p>
      )}
      {failure && (
        <p className={n.problem} role="alert">
          {failure}
        </p>
      )}
      <div className={n.buttons}>
        {onCancel && (
          <Button size="sm" onClick={onCancel}>
            {t("cancel")}
          </Button>
        )}
        <Button size="sm" variant="pri" type="submit" disabled={!!problem || busy}>
          {t("createAndAdd")}
        </Button>
      </div>
    </form>
  );
}
