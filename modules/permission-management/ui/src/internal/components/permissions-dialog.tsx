import { errorMessage } from "@cairn-go/client";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  ErrorAlert,
  type RowDialogProps,
} from "@cairn-go/ui";
import {
  PermissionManagementPermissionsGetProviderName as Provider,
  type PermissionManagementPermissionsGetParams,
} from "../api/model/index.ts";
import {
  usePermissionManagementPermissionsGet,
  usePermissionManagementPermissionsUpdate,
} from "../api/permission-management.ts";
import { errorMessages } from "../errors.ts";
import { PermissionsForm } from "./permissions-form.tsx";

/** As high as the screen allows, for the list to scroll between the title and the buttons. */
const frame = "flex h-[90dvh] flex-col gap-0 overflow-hidden p-0 sm:max-w-4xl";

interface PermissionsDialogProps extends RowDialogProps {
  /** The role or the user. */
  provider: PermissionManagementPermissionsGetParams;
  /** Unknown when only the address says whose permissions to open: the API gives it. */
  name?: string | undefined;
}

export function PermissionsDialog({
  provider,
  name,
  open,
  onOpenChange,
  onCloseAutoFocus,
}: PermissionsDialogProps) {
  const update = usePermissionManagementPermissionsUpdate();

  return (
    <Dialog open={open} isSaving={update.isPending} onOpenChange={onOpenChange}>
      <DialogContent className={frame} onCloseAutoFocus={onCloseAutoFocus}>
        <Permissions
          provider={provider}
          name={name}
          update={update}
          onDone={() => {
            onOpenChange(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

interface HolderDialogProps extends RowDialogProps {
  id: string;
  name: string;
}

/** The permissions of a role, opened from a row of any list that shows it. */
export function RolePermissionsDialog({ id, ...props }: HolderDialogProps) {
  return <PermissionsDialog provider={{ providerName: Provider.R, providerKey: id }} {...props} />;
}

/** The same for a user. */
export function UserPermissionsDialog({ id, ...props }: HolderDialogProps) {
  return <PermissionsDialog provider={{ providerName: Provider.U, providerKey: id }} {...props} />;
}

interface PermissionsProps {
  provider: PermissionManagementPermissionsGetParams;
  /** Known before the permissions are, when a list shows it. */
  name: string | undefined;
  update: ReturnType<typeof usePermissionManagementPermissionsUpdate>;
  onDone: () => void;
}

function Permissions({ name, ...props }: PermissionsProps) {
  // Nothing is kept once the dialog closes: it always opens on the current grants,
  // and a change has no query to invalidate.
  const list = usePermissionManagementPermissionsGet(props.provider, { query: { gcTime: 0 } });

  const shownName = name ?? list.data?.entityDisplayName;

  return (
    <>
      <DialogHeader className="border-b bg-muted/30 py-4 pr-12 pl-4 text-left sm:pl-6">
        <DialogTitle>
          {shownName === undefined ? "Permissions" : `Permissions of ${shownName}`}
        </DialogTitle>
        <DialogDescription>
          You can grant and revoke the permissions that you have yourself, or any of them as an
          administrator.
        </DialogDescription>
      </DialogHeader>
      {/* The form stays when the list is read again in vain. */}
      {list.data ? (
        <PermissionsForm {...props} list={list.data} />
      ) : (
        <div className="p-4 sm:px-6">
          {list.isError ? (
            <ErrorAlert>{errorMessage(list.error, errorMessages)}</ErrorAlert>
          ) : (
            <p role="status" className="text-sm text-muted-foreground">
              Loading the permissions…
            </p>
          )}
        </div>
      )}
    </>
  );
}
