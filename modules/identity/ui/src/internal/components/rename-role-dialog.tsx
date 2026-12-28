import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  type RowDialogProps,
} from "@cairn-go/ui";
import { useIdentityRolesUpdate } from "../api/identity.ts";
import type { IdentityRoleDto } from "../api/model/index.ts";
import { useRefresh } from "../refresh.ts";
import { RoleNameForm } from "./role-name-form.tsx";

interface RenameRoleDialogProps extends RowDialogProps {
  role: IdentityRoleDto;
}

export function RenameRoleDialog({
  role,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: RenameRoleDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent onCloseAutoFocus={onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle>Rename {role.name}</DialogTitle>
          <DialogDescription>Its users and its permissions stay the same.</DialogDescription>
        </DialogHeader>
        <RenameRoleForm
          role={role}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

function RenameRoleForm({ role, onDone }: { role: IdentityRoleDto; onDone: () => void }) {
  const refresh = useRefresh();
  const update = useIdentityRolesUpdate({
    mutation: {
      onSuccess: async () => {
        await refresh();
        onDone();
      },
    },
  });

  return (
    <RoleNameForm
      name={role.name}
      action="Rename"
      save={{
        ...update,
        mutate: (data) => {
          update.mutate({ id: role.id, data });
        },
      }}
    />
  );
}
