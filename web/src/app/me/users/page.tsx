import { RequirePermission } from "@/components/shell/RequirePermission";
import { PagePlaceholder } from "@/components/shell/PagePlaceholder";
import { PERM_USER_MANAGE } from "@/components/shell/routes";

export default function Page() {
  return (
    <RequirePermission perm={PERM_USER_MANAGE}>
      <PagePlaceholder page="users" />
    </RequirePermission>
  );
}
