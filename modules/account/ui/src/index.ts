import type { MenuEntry } from "@cairn-go/module";
import type { AnyRoute } from "@tanstack/react-router";
import { errorPath, errorRoute } from "./internal/routes.tsx";

export { UserMenu } from "./internal/components/user-menu.tsx";
export { loadCurrentUser, type CurrentUser } from "./internal/current-user.ts";

export const routes: readonly AnyRoute[] = [errorRoute];

export const menu: MenuEntry[] = [];

export const publicPaths = [errorPath];
