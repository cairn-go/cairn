import { errorMessage, inputMessage } from "@cairn-go/client";
import {
  Accordion,
  Badge,
  Button,
  DialogClose,
  DialogFooter,
  ErrorAlert,
  SearchInput,
} from "@cairn-go/ui";
import { zodResolver } from "@hookform/resolvers/zod";
import { UserCheck } from "lucide-react";
import { useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import type {
  PermissionManagementGetPermissionListResultDto,
  PermissionManagementPermissionsGetParams,
} from "../api/model/index.ts";
import type { usePermissionManagementPermissionsUpdate } from "../api/permission-management.ts";
import { PermissionManagementPermissionsUpdateBody } from "../api/permission-management.zod.ts";
import { errorMessages } from "../errors.ts";
import { countGranted, search, selectAll } from "../tree.ts";
import { PermissionGroup } from "./permission-group.tsx";
import { SelectAll } from "./select-all.tsx";

interface PermissionsFormProps {
  /** The role or the user. */
  provider: PermissionManagementPermissionsGetParams;
  list: PermissionManagementGetPermissionListResultDto;
  /** The mutation that saves, which the dialog waits for before it closes. */
  update: ReturnType<typeof usePermissionManagementPermissionsUpdate>;
  onDone: () => void;
}

export function PermissionsForm({ provider, list, update, onDone }: PermissionsFormProps) {
  const permissions = list.groups.flatMap((group) => group.permissions);
  const grantedNames = permissions.filter(({ isGranted }) => isGranted).map(({ name }) => name);
  const form = useForm({
    resolver: zodResolver(PermissionManagementPermissionsUpdateBody, { error: inputMessage }),
    // As first read: these do not follow the list when it is read again.
    defaultValues: { grantedNames, previousGrantedNames: grantedNames },
  });
  const granted = useWatch({ control: form.control, name: "grantedNames" });
  const change = (names: string[]) => {
    // What is ticked during a save would be neither saved nor shown to be lost.
    if (!update.isPending) {
      form.setValue("grantedNames", names);
    }
  };
  const inherited = permissions.filter(({ grantedByRoles }) => grantedByRoles.length > 0).length;
  const [text, setText] = useState("");
  const [closed, setClosed] = useState<string[]>([]);
  const foundGroups = search(list.groups, text);
  const foundNames = foundGroups.map(({ group }) => group.name);

  return (
    <>
      {/* Out of the form, which Enter in the search would save. */}
      <div className="flex flex-col gap-3 border-b px-4 py-4 sm:px-6">
        <SearchInput
          label="Search permissions"
          value={text}
          onChange={(value) => {
            setText(value);
            // What it finds shows at once.
            setClosed([]);
          }}
        />
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary">
            {`${String(countGranted(granted, permissions))} / ${String(permissions.length)} granted`}
          </Badge>
          {inherited > 0 && (
            <Badge variant="outline">
              <UserCheck aria-hidden />
              {`${String(inherited)} inherited`}
            </Badge>
          )}
          <div className="ml-auto">
            <SelectAll
              id="permissions-all"
              label="Select all"
              selection={selectAll(
                foundGroups.flatMap(({ found }) => found),
                granted,
                permissions,
              )}
              onChange={change}
            />
          </div>
        </div>
      </div>
      <form
        noValidate
        className="flex min-h-0 flex-1 flex-col"
        onSubmit={(event) => {
          void form.handleSubmit((data) => {
            if (hasSameNames(data.grantedNames, data.previousGrantedNames)) {
              onDone();
              return;
            }
            update.mutate({ params: provider, data }, { onSuccess: onDone });
          })(event);
        }}
      >
        <div className="min-h-0 flex-1 overflow-y-auto px-4 sm:px-6">
          <Accordion
            type="multiple"
            value={foundNames.filter((name) => !closed.includes(name))}
            onValueChange={(open) => {
              setClosed(foundNames.filter((name) => !open.includes(name)));
            }}
          >
            {foundGroups.map(({ group, found, shown }) => (
              <PermissionGroup
                key={group.name}
                group={group}
                found={found}
                shown={shown}
                granted={granted}
                onChange={change}
              />
            ))}
          </Accordion>
          {foundGroups.length === 0 && (
            <p role="status" className="py-8 text-center text-sm text-muted-foreground">
              No permission was found.
            </p>
          )}
        </div>
        {update.isError && (
          <div className="border-t px-4 py-3 sm:px-6">
            <ErrorAlert>{errorMessage(update.error, errorMessages)}</ErrorAlert>
          </div>
        )}
        <DialogFooter className="flex-row justify-end border-t bg-muted/30 px-4 py-4 sm:px-6">
          <DialogClose asChild>
            <Button variant="outline" disabled={update.isPending}>
              Cancel
            </Button>
          </DialogClose>
          <Button type="submit" disabled={update.isPending}>
            Save
          </Button>
        </DialogFooter>
      </form>
    </>
  );
}

/** Whatever their order: what is revoked then granted again comes last. */
function hasSameNames(names: string[], others: string[]) {
  return names.length === others.length && names.every((name) => others.includes(name));
}
