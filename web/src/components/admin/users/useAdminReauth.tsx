"use client";

/** 后台里要近期认证的几件事 (建账号、发设定码、给「管理员」) 用的 useReauth: 小窗是中文的, 说法按做的是哪一件 */
import { usePathname, useSearchParams } from "next/navigation";
import { useReauth, type Reauth } from "@/components/auth/useReauth";
import { InChinese } from "@/i18n/InChinese";

/** 在这个人的侧板里做的事: 从第三方那边回来时, 侧板还开着这个人 (开着谁写在地址里), 再点一次就行 */
export function useSheetReauth(what: string): { guard: (action: () => Promise<unknown>) => Promise<boolean>; dialog: Reauth["dialog"] } {
  const { guard, dialog } = useReauth();
  const params = useSearchParams().toString();
  const here = usePathname() + (params && `?${params}`);
  const words = { password: `${what}之前，再输一次密码。`, thirdParty: { text: `${what}之前，再用 Google 登录一次。回来以后还在这个人这里，再点一次就行。`, next: here } };
  return { guard: (action) => guard(words, action), dialog: <InChinese>{dialog}</InChinese> };
}
