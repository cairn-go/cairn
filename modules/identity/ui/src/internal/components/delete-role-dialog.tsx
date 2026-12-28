import { errorMessage } from "@cairn-go/client";
import {
  Button,
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ErrorAlert,
  type RowDialogProps,
} from "@cairn-go/ui";
import { useIdentityRolesDelete } from "../api/identity.ts";
import type { IdentityRoleDto } from "../api/model/index.ts";
import { errorMessages } from "../errors.ts";
import { useRefresh } from "../refresh.ts";

interface DeleteRoleDialogProps extends RowDialogProps {
  role: IdentityRoleDto;
}

export function DeleteRoleDialog({
  role,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: DeleteRoleDialogProps) {
  const refresh = useRefresh();
  const remove = useIdentityRolesDelete({
    mutation: {
      onSuccess: async () => {
        await refresh();
        onOpenChange(false);
      },
    },
  });

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent onCloseAutoFocus={onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle>Delete {role.name}?</DialogTitle>
          <DialogDescription>
            The users who have this role lose it, with the permissions it gives them.
          </DialogDescription>
        </DialogHeader>
        {remove.isError && <ErrorAlert>{errorMessage(remove.error, errorMessages)}</ErrorAlert>}
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="outline">Cancel</Button>
          </DialogClose>
          <Button
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => {
              remove.mutate({ id: role.id });
            }}
          >
            Delete
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
