import { errorMessage } from "@cairn-go/client";
import {
  ListFrame,
  LiveSearch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  type useRowDialog,
} from "@cairn-go/ui";
import { keepPreviousData } from "@tanstack/react-query";
import { usePageAddress } from "../address.ts";
import type { PermissionManagementUserLookupDto } from "../api/model/index.ts";
import { usePermissionManagementUsersGetList } from "../api/permission-management.ts";
import { permissionManagementUsersGetListQueryFilterMax } from "../api/permission-management.zod.ts";
import { errorMessages } from "../errors.ts";
import { PermissionsButton } from "./permissions-button.tsx";
import { UserPermissionsDialog } from "./permissions-dialog.tsx";

const pageSize = 10;

interface UsersProps {
  /** Makes what a button of a row does to open a dialog, which the page shows. */
  opens: ReturnType<typeof useRowDialog>["opens"];
}

export function Users({ opens }: UsersProps) {
  const { address, change } = usePageAddress();
  const users = usePermissionManagementUsersGetList(
    {
      filter: address.userSearch,
      skipCount: (address.userPage - 1) * pageSize,
      maxResultCount: pageSize,
    },
    { query: { placeholderData: keepPreviousData } },
  );

  return (
    <section className="flex flex-col gap-4">
      <header className="flex flex-col gap-1">
        <h2 id="users" className="text-lg font-semibold">
          Users
        </h2>
        <p className="text-sm text-muted-foreground">
          Choose what one person may do, besides what their roles allow.
        </p>
      </header>
      <ListFrame
        toolbar={
          <LiveSearch
            label="Search by name or email"
            value={address.userSearch}
            maxLength={permissionManagementUsersGetListQueryFilterMax}
            onSearch={(userSearch) => {
              change({ userSearch, userPage: 1 }, { replace: true });
            }}
          />
        }
        error={users.isError ? errorMessage(users.error, errorMessages) : undefined}
        total={users.data?.totalCount}
        pages={{
          page: address.userPage,
          size: pageSize,
          isLoading: users.isPlaceholderData,
          onChange: (userPage) => {
            change({ userPage });
          },
        }}
        empty="No user was found."
      >
        {users.data && <UsersTable users={users.data.items} opens={opens} />}
      </ListFrame>
    </section>
  );
}

interface UsersTableProps extends UsersProps {
  users: PermissionManagementUserLookupDto[];
}

function UsersTable({ users, opens }: UsersTableProps) {
  return (
    <Table aria-labelledby="users">
      <TableHeader>
        <TableRow>
          <TableHead>Name</TableHead>
          <TableHead>Email</TableHead>
          <TableHead>
            <span className="sr-only">Actions</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {users.map((user) => (
          <TableRow key={user.id}>
            <TableHead scope="row">{user.name}</TableHead>
            <TableCell>{user.email}</TableCell>
            <TableCell className="text-right">
              <PermissionsButton
                name={user.name}
                onClick={opens((row) => (
                  <UserPermissionsDialog id={user.id} name={user.name} {...row} />
                ))}
              />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
