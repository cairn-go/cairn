import { errorMessage } from "@cairn-go/client";
import { usePermission } from "@cairn-go/module";
import {
  Badge,
  Button,
  ListFrame,
  LiveSearch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  useRowDialog,
} from "@cairn-go/ui";
import { keepPreviousData } from "@tanstack/react-query";
import { useContext, useRef } from "react";
import { useListAddress } from "../address.ts";
import { useIdentityUsersGetList } from "../api/identity.ts";
import { identityUsersGetListQueryFilterMax } from "../api/identity.zod.ts";
import type { IdentityUserDto } from "../api/model/index.ts";
import { UserRolesDialog } from "../components/user-roles-dialog.tsx";
import { errorMessages } from "../errors.ts";
import { permissions } from "../permissions.ts";
import { IdentityPagesSlots } from "../slots.ts";

const pageSize = 10;

export function UsersPage() {
  const { search, page, onSearch, onPage } = useListAddress();
  const heading = useRef<HTMLHeadingElement>(null);
  const { dialog, opens } = useRowDialog(heading);
  const users = useIdentityUsersGetList(
    { filter: search, skipCount: (page - 1) * pageSize, maxResultCount: pageSize },
    { query: { placeholderData: keepPreviousData } },
  );

  return (
    <section className="flex flex-col gap-6">
      <header className="flex flex-col gap-1">
        <h1
          id="users"
          ref={heading}
          tabIndex={-1}
          className="text-2xl font-semibold tracking-tight"
        >
          Users
        </h1>
        <p className="text-sm text-muted-foreground">Manage identities and role assignments.</p>
      </header>
      <ListFrame
        toolbar={
          <LiveSearch
            label="Search by name or email"
            value={search}
            maxLength={identityUsersGetListQueryFilterMax}
            onSearch={onSearch}
          />
        }
        error={users.isError ? errorMessage(users.error, errorMessages) : undefined}
        total={users.data?.totalCount}
        pages={{ page, size: pageSize, isLoading: users.isPlaceholderData, onChange: onPage }}
        empty="No user was found."
      >
        {users.data && <UsersTable users={users.data.items} opens={opens} />}
      </ListFrame>
      {dialog}
    </section>
  );
}

interface UsersTableProps {
  users: IdentityUserDto[];
  opens: ReturnType<typeof useRowDialog>["opens"];
}

function UsersTable({ users, opens }: UsersTableProps) {
  const mayManageRoles = usePermission(permissions.manageUserRoles);
  const { UserAction } = useContext(IdentityPagesSlots);
  const mayAct = mayManageRoles || UserAction !== undefined;

  return (
    <Table aria-labelledby="users">
      <TableHeader>
        <TableRow>
          <TableHead>Name</TableHead>
          <TableHead>Email</TableHead>
          <TableHead>Roles</TableHead>
          {mayAct && (
            <TableHead>
              <span className="sr-only">Actions</span>
            </TableHead>
          )}
        </TableRow>
      </TableHeader>
      <TableBody>
        {users.map((user) => (
          <TableRow key={user.id}>
            <TableHead scope="row">{user.name}</TableHead>
            <TableCell>{user.email}</TableCell>
            <TableCell>
              <div className="flex flex-wrap gap-1">
                {user.roles.map((role) => (
                  <Badge key={role.id} variant="secondary">
                    {role.name}
                  </Badge>
                ))}
              </div>
            </TableCell>
            {mayAct && (
              <TableCell>
                <div className="flex justify-end gap-2">
                  {mayManageRoles && (
                    <Button
                      variant="outline"
                      size="sm"
                      aria-haspopup="dialog"
                      aria-label={`Edit the roles of ${user.name}`}
                      onClick={opens((row) => (
                        <UserRolesDialog user={user} {...row} />
                      ))}
                    >
                      Edit roles
                    </Button>
                  )}
                  {UserAction && (
                    <UserAction.Button
                      name={user.name}
                      onClick={opens((row) => (
                        <UserAction.Dialog id={user.id} name={user.name} {...row} />
                      ))}
                    />
                  )}
                </div>
              </TableCell>
            )}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}
