import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@cairn-go/ui";
import { useState } from "react";
import { useIdentityRolesCreate } from "../api/identity.ts";
import { useRefresh } from "../refresh.ts";
import { RoleNameForm } from "./role-name-form.tsx";

export function CreateRoleDialog() {
  const [open, setOpen] = useState(false);

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button>New role</Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New role</DialogTitle>
          <DialogDescription>Users get the permissions of the roles they have.</DialogDescription>
        </DialogHeader>
        <CreateRoleForm
          onDone={() => {
            setOpen(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

function CreateRoleForm({ onDone }: { onDone: () => void }) {
  const refresh = useRefresh();
  const create = useIdentityRolesCreate({
    mutation: {
      onSuccess: async () => {
        await refresh();
        onDone();
      },
    },
  });

  return (
    <RoleNameForm
      name=""
      action="Create"
      save={{
        ...create,
        mutate: (data) => {
          create.mutate({ data });
        },
      }}
    />
  );
}
