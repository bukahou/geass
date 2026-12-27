import { useTranslations } from "next-intl";
import type { AuthResult } from "@/api/v2/generated/model";
import { startSession } from "@/components/auth/startSession";
import { useAuthStore } from "@/store/authStore";
import { toast } from "@/store/toastStore";

/**
 * 改密、换邮箱做成之后: 存下回答里新的登录, 说一声 (done)。
 * 回答里没有登录时本机退出, 外壳会带去登录页, 登录好再回到这里。
 */
export function useKeepSession() {
  const t = useTranslations("me.security");
  return (result: { session?: AuthResult }, done: string) => {
    if (startSession(result.session)) return toast(done);
    toast(t("signInAgain"));
    useAuthStore.getState().logout();
  };
}
