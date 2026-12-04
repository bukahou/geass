"use client";

/**
 * 一页里卡片的写法 —— 由页面声明, 片架 / 网格 (含共用的 PosterGrid、CardRail) 里的卡都照它画, 不必层层传参:
 *   lead="title"  大字写片名 (主演页: 这一页全是她的作品, 不重复写主演名)
 *   volume        标出卷号 (系列页「第 3 卷」、3D 的系列一排「第 3 集」)
 */
import { createContext, useContext } from "react";

export interface CardMode {
  lead?: "title";
  volume?: boolean;
}

export const CardModeContext = createContext<CardMode>({});

export const useCardMode = () => useContext(CardModeContext);
