import { RequirePermission } from "@/components/shell/RequirePermission";
import { PagePlaceholder } from "@/components/shell/PagePlaceholder";
import { PERM_ADULT } from "@/components/shell/routes";

export default function Page() {
  return (
    <RequirePermission perm={PERM_ADULT}>
      <PagePlaceholder page="private" />
    </RequirePermission>
  );
}
