import { redirect } from "next/navigation";
import { USERS_PATH } from "@/components/admin/adminPath";

/** 人员管理并进了后台的「用户」; 旧地址跳过去, 没有权限的人在那里看到「没有权限」 */
export default function Page() {
  redirect(USERS_PATH);
}
