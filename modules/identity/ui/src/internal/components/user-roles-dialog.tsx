import { errorMessage, inputMessage } from "@cairn-go/client";
import {
  Button,
  Checkbox,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  ErrorAlert,
  Field,
  FieldLabel,
  type RowDialogProps,
} from "@cairn-go/ui";
import { zodResolver } from "@hookform/resolvers/zod";
import { Controller, useForm } from "react-hook-form";
import {
  useIdentityUsersGetAssignableRoles,
  useIdentityUsersUpdateRoles,
} from "../api/identity.ts";
import { IdentityUsersUpdateRolesBody } from "../api/identity.zod.ts";
import type { IdentityRoleDto, IdentityUserDto } from "../api/model/index.ts";
import { errorMessages } from "../errors.ts";
import { useRefresh } from "../refresh.ts";

interface UserRolesDialogProps extends RowDialogProps {
  user: IdentityUserDto;
}

export function UserRolesDialog({
  user,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: UserRolesDialogProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent onCloseAutoFocus={onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle>Roles of {user.name}</DialogTitle>
          <DialogDescription>
            You can give and remove the roles that you have yourself, or any of them as an
            administrator.
          </DialogDescription>
        </DialogHeader>
        <AssignableRoles
          user={user}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

interface UserRolesProps {
  user: IdentityUserDto;
  onDone: () => void;
}

function AssignableRoles(props: UserRolesProps) {
  const assignable = useIdentityUsersGetAssignableRoles();

  // The form stays, with what is ticked, when the roles are read again in vain.
  if (assignable.data) {
    return <UserRolesForm {...props} assignable={assignable.data.items} />;
  }
  return (
    assignable.isError && <ErrorAlert>{errorMessage(assignable.error, errorMessages)}</ErrorAlert>
  );
}

function UserRolesForm({
  user,
  onDone,
  assignable,
}: UserRolesProps & { assignable: IdentityRoleDto[] }) {
  const refresh = useRefresh();
  const update = useIdentityUsersUpdateRoles({
    mutation: {
      // Also after a refusal: the user's roles may have changed meanwhile.
      onSettled: async (_updated, error) => {
        await refresh();
        if (!error) {
          onDone();
        }
      },
    },
  });
  const heldIds = user.roles.map(({ id }) => id);
  const form = useForm({
    resolver: zodResolver(IdentityUsersUpdateRolesBody, { error: inputMessage }),
    defaultValues: { roleIds: heldIds, previousRoleIds: heldIds },
  });
  const assignableIds = new Set(assignable.map(({ id }) => id));
  // The caller cannot change these, but sees that the user has them.
  const others = user.roles.filter(({ id }) => !assignableIds.has(id));

  return (
    <form
      noValidate
      className="flex flex-col gap-6"
      onSubmit={(event) => {
        void form.handleSubmit((data) => {
          update.mutate({ id: user.id, data });
        })(event);
      }}
    >
      <Controller
        control={form.control}
        name="roleIds"
        render={({ field }) => (
          <div className="flex max-h-80 flex-col gap-3 overflow-y-auto">
            {[...others, ...assignable].map((role) => (
              <Field key={role.id} orientation="horizontal">
                <Checkbox
                  id={role.id}
                  checked={field.value.includes(role.id)}
                  disabled={!assignableIds.has(role.id)}
                  onCheckedChange={(checked) => {
                    field.onChange(
                      checked === true
                        ? [...field.value, role.id]
                        : field.value.filter((id) => id !== role.id),
                    );
                  }}
                />
                <FieldLabel htmlFor={role.id}>{role.name}</FieldLabel>
              </Field>
            ))}
            {others.length + assignable.length === 0 && (
              <p className="text-sm text-muted-foreground">You have no role to give.</p>
            )}
          </div>
        )}
      />
      {update.isError && <ErrorAlert>{errorMessage(update.error, errorMessages)}</ErrorAlert>}
      <DialogFooter>
        <Button type="submit" disabled={update.isPending}>
          Save
        </Button>
      </DialogFooter>
    </form>
  );
}
