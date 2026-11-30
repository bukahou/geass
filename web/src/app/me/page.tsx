import { redirect } from "next/navigation";

/** /me 落到「历史」: 「我的」也以内容为主, 个人信息是后面的一个页签 (/me/profile) */
export default function Page() {
  redirect("/me/history");
}
