"use client";

/**
 * 「新建账号」按钮与它打开的小窗。
 * ⭐ 点了先问接口最近认证过没有, 没有就先确认是本人, 免得填完才问。
 * ⭐ 去第三方那边认证的, 回来时地址里带着 ?new=1, 直接打开小窗接着建。
 */
import { useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { loadMySignIn } from "@/api/auth";
import { useReauth } from "@/components/auth/useReauth";
import { Button } from "@/components/desk";
import { InChinese } from "@/i18n/InChinese";
import { toast } from "@/store/toastStore";
import { newAccountHref, NEW_ACCOUNT_PARAM, usersHref } from "../adminPath";
import { CreateAccountDialog } from "./CreateAccountDialog";

export function NewAccount() {
  const router = useRouter();
  const returned = useSearchParams().has(NEW_ACCOUNT_PARAM);
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState(false);
  const { ask, guard, dialog } = useReauth();
  const wordsFor = (since: string, lost = "") => ({
    password: `${since}建账号之前，再输一次密码。`,
    thirdParty: { text: `${since}再用 Google 登录一次，就会回到这里接着建账号${lost}。`, next: newAccountHref },
  });
  const start = async () => {
    setAsking(true);
    try {
      const { reauthValid, reauthMethod, reauthWindowSeconds } = await loadMySignIn();
      if (reauthValid || (await ask(wordsFor(`登录已经超过 ${Math.round(reauthWindowSeconds / 60)} 分钟。`), reauthMethod))) setOpen(true);
    } catch {
      toast("没有成功，请再试一次");
    } finally {
      setAsking(false);
    }
  };
  const close = () => {
    setOpen(false);
    if (returned) router.replace(usersHref({}), { scroll: false });
  };
  return (
    <>
      <Button size="sm" variant="pri" disabled={asking} onClick={() => void start()}>
        新建账号
      </Button>
      <InChinese>
        {/* 填的时候又过了时限: 输密码的认证完接着交, 填过的还在; 去第三方那边的, 填过的 (别人的邮箱) 不存下来, 先说一声 */}
        {(open || returned) && <CreateAccountDialog guard={(action) => guard(wordsFor("登录时间有点久了。", "，刚才填的要重新填"), action)} onClose={close} />}
        {dialog}
      </InChinese>
    </>
  );
}
