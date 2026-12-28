import { errorMessage } from "@cairn-go/client";
import { usePermission } from "@cairn-go/module";
import {
  Badge,
  Button,
  ListFrame,
  LiveSearch,
  matches,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  useRowDialog,
} from "@cairn-go/ui";
import { useContext, useRef } from "react";
import { useListAddress } from "../address.ts";
import { useIdentityRolesGetList } from "../api/identity.ts";
import { CreateRoleDialog } from "../components/create-role-dialog.tsx";
import { DeleteRoleDialog } from "../components/delete-role-dialog.tsx";
import { RenameRoleDialog } from "../components/rename-role-dialog.tsx";
import { errorMessages } from "../errors.ts";
import { permissions } from "../permissions.ts";
import { IdentityPagesSlots } from "../slots.ts";

export function RolesPage() {
  const { search, onSearch } = useListAddress();
  const roles = useIdentityRolesGetList();
  const found = roles.data?.items.filter(({ name }) => matches(name, search));
  const heading = useRef<HTMLHeadingElement>(null);
  const { dialog, opens } = useRowDialog(heading);
  const mayCreate = usePermission(permissions.createRole);
  const mayRename = usePermission(permissions.updateRole);
  const mayDelete = usePermission(permissions.deleteRole);
  const { RoleAction } = useContext(IdentityPagesSlots);

  return (
    <section className="flex flex-col gap-6">
      <header className="flex flex-col gap-1">
        <h1
          id="roles"
          ref={heading}
          tabIndex={-1}
          className="text-2xl font-semibold tracking-tight"
        >
          Roles
        </h1>
        <p className="text-sm text-muted-foreground">Maintain role definitions.</p>
      </header>
      <ListFrame
        toolbar={
          <>
            <LiveSearch label="Search by name" value={search} onSearch={onSearch} />
            {mayCreate && <CreateRoleDialog />}
          </>
        }
        error={roles.isError ? errorMessage(roles.error, errorMessages) : undefined}
        total={found?.length}
        empty="No role was found."
      >
        {found && (
          <Table aria-labelledby="roles">
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>
                  <span className="sr-only">Actions</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {found.map((role) => (
                <TableRow key={role.id}>
                  <TableHead scope="row">{role.name}</TableHead>
                  <TableCell>
                    <div className="flex min-h-8 items-center justify-end gap-2">
                      {role.isStatic && <Badge variant="secondary">Built in</Badge>}
                      {RoleAction && (
                        <RoleAction.Button
                          name={role.name}
                          onClick={opens((row) => (
                            <RoleAction.Dialog id={role.id} name={role.name} {...row} />
                          ))}
                        />
                      )}
                      {!role.isStatic && mayRename && (
                        <Button
                          variant="outline"
                          size="sm"
                          aria-haspopup="dialog"
                          aria-label={`Rename ${role.name}`}
                          onClick={opens((row) => (
                            <RenameRoleDialog role={role} {...row} />
                          ))}
                        >
                          Rename
                        </Button>
                      )}
                      {!role.isStatic && mayDelete && (
                        <Button
                          variant="outline"
                          size="sm"
                          aria-haspopup="dialog"
                          aria-label={`Delete ${role.name}`}
                          onClick={opens((row) => (
                            <DeleteRoleDialog role={role} {...row} />
                          ))}
                        >
                          Delete
                        </Button>
                      )}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </ListFrame>
      {dialog}
    </section>
  );
}
