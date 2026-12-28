import { useRowDialog } from "@cairn-go/ui";
import { useRef } from "react";
import { usePageAddress } from "../address.ts";
import {
  PermissionManagementPermissionsGetProviderName as Provider,
  type PermissionManagementPermissionsGetParams,
} from "../api/model/index.ts";
import { PermissionsDialog } from "../components/permissions-dialog.tsx";
import { Roles } from "../components/roles.tsx";
import { Users } from "../components/users.tsx";

export function PermissionsPage() {
  const { address, change } = usePageAddress();
  const heading = useRef<HTMLHeadingElement>(null);
  const { dialog, opens } = useRowDialog(heading);
  const opened = providerOf(address);

  return (
    <div className="flex flex-col gap-8">
      <h1 ref={heading} tabIndex={-1} className="text-2xl font-semibold tracking-tight">
        Permissions
      </h1>
      <Roles opens={opens} />
      <Users opens={opens} />
      {dialog}
      {opened && (
        <PermissionsDialog
          key={opened.providerKey}
          provider={opened}
          open
          onOpenChange={() => {
            change({ role: undefined, user: undefined }, { replace: true });
          }}
          onCloseAutoFocus={(event) => {
            // No button opened it.
            event.preventDefault();
            heading.current?.focus();
          }}
        />
      )}
    </div>
  );
}

/** The role or the user that the address names. */
function providerOf(address: {
  role?: string | undefined;
  user?: string | undefined;
}): PermissionManagementPermissionsGetParams | undefined {
  if (address.role !== undefined) {
    return { providerName: Provider.R, providerKey: address.role };
  }
  return address.user === undefined
    ? undefined
    : { providerName: Provider.U, providerKey: address.user };
}
