import type { CurrentUser } from "@cairn-go/account";
import type { MenuEntry } from "@cairn-go/module";
import { createContext, useContext } from "react";

/** What the frames show of the app and of its user. */
interface Shell {
  title: string;
  icon: string;
  /** What the user may open, wherever it shows. */
  menu: readonly MenuEntry[];
  /** Nobody on the pages open to everyone. */
  user: CurrentUser | undefined;
}

export const ShellContext = createContext<Shell | undefined>(undefined);

export function useShell(): Shell {
  const shell = useContext(ShellContext);
  if (!shell) {
    throw new Error("the frames of @cairn-go/shell only show in its app");
  }
  return shell;
}
