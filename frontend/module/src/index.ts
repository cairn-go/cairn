import type { QueryClient } from "@tanstack/react-query";
import {
  createRootRouteWithContext,
  notFound,
  type AnyRoute,
  type Register,
  type RootRoute,
} from "@tanstack/react-router";
import type { ComponentType } from "react";

/** What the app gives to every page. */
export interface RouterContext {
  queryClient: QueryClient;
  /** Names of the permissions granted to the user. */
  permissions: ReadonlySet<string>;
}

/** The parent of every module's routes. The app gives it the layout. */
export const rootRoute: RootRoute<Register, undefined, RouterContext> =
  createRootRouteWithContext<RouterContext>()();

/** A link of the app's menu to a module's page. */
export interface MenuEntry {
  label: string;
  /** From `lucide-react`. It stands alone when the sidebar is reduced. */
  icon: ComponentType;
  /**
   * The path, written out: a route only knows its own `to` once the app has assembled it.
   * With a parameter, as in `/shelves/$shelfId/books`, the entry shows only where the
   * address gives it.
   */
  to: string;
  /** The title that it shows under, with the other entries that name it. */
  group?: string;
  /** What to notice of the page, such as a number. It reads the address by itself. */
  badge?: ComponentType;
  /** Hides the entry from users without it. The API refuses them on its own. */
  permission?: string;
}

/** What the `index.ts` of a module's React package exports, for the app to assemble. */
export interface UiModule {
  routes: readonly AnyRoute[];
  menu: readonly MenuEntry[];
  /** Paths of the pages open to everyone: the app shows them without loading the user. */
  publicPaths?: readonly string[];
}

/** Whether the user has a permission, to show only what they can do. */
export function usePermission(name: string): boolean {
  const { permissions }: RouterContext = rootRoute.useRouteContext();
  return permissions.has(name);
}

/**
 * Hides a page from users without a permission, as if it did not exist: the
 * route's `beforeLoad: requirePermission("Identity.Roles")`.
 */
export function requirePermission(name: string): (options: { context: RouterContext }) => void {
  return ({ context }) => {
    if (!context.permissions.has(name)) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- how TanStack Router answers it
      throw notFound();
    }
  };
}
