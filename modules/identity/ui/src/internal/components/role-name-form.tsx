import { errorMessage, inputMessage } from "@cairn-go/client";
import { Button, DialogFooter, Field, FieldError, FieldLabel, Input } from "@cairn-go/ui";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { IdentityRolesCreateBody } from "../api/identity.zod.ts";
import type { IdentityCreateRoleDto } from "../api/model/index.ts";
import { errorMessages } from "../errors.ts";

interface RoleNameFormProps {
  name: string;
  /** The text of the button. */
  action: string;
  /** The mutation that saves the name. */
  save: { mutate: (data: IdentityCreateRoleDto) => void; isPending: boolean; error: unknown };
}

/** The form of a new role and of a renamed one, whose names obey the same rules. */
export function RoleNameForm({ name, action, save }: RoleNameFormProps) {
  const form = useForm({
    resolver: zodResolver(IdentityRolesCreateBody, { error: inputMessage }),
    defaultValues: { name },
  });
  const refusal =
    form.formState.errors.name?.message ??
    (save.error ? errorMessage(save.error, errorMessages) : undefined);

  return (
    <form
      noValidate
      className="flex flex-col gap-6"
      onSubmit={(event) => {
        void form.handleSubmit(save.mutate)(event);
      }}
    >
      <Field data-invalid={refusal !== undefined}>
        <FieldLabel htmlFor="name">Name</FieldLabel>
        <Input id="name" aria-invalid={refusal !== undefined} {...form.register("name")} />
        <FieldError>{refusal}</FieldError>
      </Field>
      <DialogFooter>
        <Button type="submit" disabled={save.isPending}>
          {action}
        </Button>
      </DialogFooter>
    </form>
  );
}
