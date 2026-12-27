"use client";

import { useAuthStore } from "@/store/authStore";
import { meLinksFor, type MeLink } from "./routes";

/** 现在登录的这个账号看得到的「我的」入口: 页签与头像菜单都用它 */
export const useMeLinks = (): MeLink[] => meLinksFor(useAuthStore((st) => st.user?.authType));
