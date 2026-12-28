import type { RowDialogProps } from "@cairn-go/ui";
import { createContext, type ComponentType, type MouseEventHandler } from "react";

/** What another module does with a user or a role: a button in the row, and the dialog that it opens. */
interface RowAction {
  Button: ComponentType<{ name: string; onClick: MouseEventHandler<HTMLButtonElement> }>;
  /** Out of the table, which may lose the row while the dialog is open. */
  Dialog: ComponentType<{ id: string; name: string } & RowDialogProps>;
}

interface Slots {
  /** An action on a user, such as opening their permissions. */
  UserAction?: RowAction;
  /** The same on a role. */
  RoleAction?: RowAction;
}

/**
 * What the app adds to the pages of the users and of the roles, which it wraps in this
 * context. It gives only what the user may do.
 */
export const IdentityPagesSlots = createContext<Slots>({});
