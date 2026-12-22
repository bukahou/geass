"use client";

/** 后台外壳要的数 (左边栏的作品总数、搜索词最多几个字) —— AdminRoom 取一次, 外壳各件与作品页从这里读。取不到是 null。 */
import { createContext, useContext } from "react";
import type { AdminShell } from "@/api/v2/generated/model";

export const ConsoleShellContext = createContext<AdminShell | null>(null);

export const useConsoleShell = () => useContext(ConsoleShellContext);
