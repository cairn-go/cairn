import { errorMessage } from "@cairn-go/client";
import {
  ListFrame,
  LiveSearch,
  matches,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  type useRowDialog,
} from "@cairn-go/ui";
import { usePageAddress } from "../address.ts";
import { usePermissionManagementRolesGetList } from "../api/permission-management.ts";
import { errorMessages } from "../errors.ts";
import { PermissionsButton } from "./permissions-button.tsx";
import { RolePermissionsDialog } from "./permissions-dialog.tsx";

interface RolesProps {
  /** Makes what a button of a row does to open a dialog, which the page shows. */
  opens: ReturnType<typeof useRowDialog>["opens"];
}

export function Roles({ opens }: RolesProps) {
  const { address, change } = usePageAddress();
  const roles = usePermissionManagementRolesGetList();
  const found = roles.data?.items.filter(({ name }) => matches(name, address.roleSearch));

  return (
    <section className="flex flex-col gap-4">
      <header className="flex flex-col gap-1">
        <h2 id="roles" className="text-lg font-semibold">
          Roles
        </h2>
        <p className="text-sm text-muted-foreground">
          Choose what everybody who has a role may do.
        </p>
      </header>
      <ListFrame
        toolbar={
          <LiveSearch
            label="Search by name"
            value={address.roleSearch}
            onSearch={(roleSearch) => {
              change({ roleSearch }, { replace: true });
            }}
          />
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
                  <TableCell className="text-right">
                    <PermissionsButton
                      name={role.name}
                      onClick={opens((row) => (
                        <RolePermissionsDialog id={role.id} name={role.name} {...row} />
                      ))}
                    />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </ListFrame>
    </section>
  );
}
