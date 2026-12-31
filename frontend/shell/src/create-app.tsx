import type { CurrentUser } from "@cairn-go/account";
import { createQueryClient } from "@cairn-go/client";
import { IdentityPagesSlots } from "@cairn-go/identity";
import { rootRoute, usePermission, type UiModule } from "@cairn-go/module";
import { grantPermission, rolePermissions, userPermissions } from "@cairn-go/permission-management";
import { Button } from "@cairn-go/ui";
import { QueryClientProvider } from "@tanstack/react-query";
import {
  createRoute,
  createRouter,
  Link,
  Outlet,
  redirect,
  RouterProvider,
  type RouterHistory,
} from "@tanstack/react-router";
import type { ComponentType, ReactElement } from "react";
import { HomeLink, PlainFrame, SidebarFrame, type FrameProps } from "./frames.tsx";
import { entriesAt } from "./menu.ts";
import { ShellContext, useShell } from "./shell.ts";

/** What an application gives, to get everything around its pages. */
export interface AppConfig {
  /** The name of the application. */
  title: string;
  /** The address of its icon, which is square. */
  icon: string;
  /** In the order of the menu. */
  modules: readonly UiModule[];
  /**
   * What is around the pages of a user, instead of `SidebarFrame`. It may show it with content of
   * its own, choose another frame by the address, and fill the slots of its modules.
   */
  Frame?: ComponentType<FrameProps>;
}

/**
 * The app as this user sees it, which `start` shows once it has loaded them. The tests of an
 * application render it by themselves, with a history in memory. Without a user, only the pages
 * open to everyone make sense.
 */
export function createApp(
  { title, icon, modules, Frame = SidebarFrame }: AppConfig,
  user: CurrentUser | undefined,
  history?: RouterHistory,
): ReactElement {
  const queryClient = createQueryClient();
  const permissions: ReadonlySet<string> = new Set(user?.permissions);
  const menu = modules
    .flatMap((module) => module.menu)
    .filter(({ permission }) => permission === undefined || permissions.has(permission));

  const homeRoute = createRoute({
    getParentRoute: () => rootRoute,
    path: "/",
    beforeLoad: () => {
      const [first] = entriesAt(menu, {});
      if (first) {
        // eslint-disable-next-line @typescript-eslint/only-throw-error -- how TanStack Router redirects
        throw redirect({ to: first.to, replace: true });
      }
    },
    component: () => <p>There is nothing here for you yet.</p>,
  });
  rootRoute.update({
    component: () => <FramedPage Frame={Frame} />,
    notFoundComponent: UnknownPage,
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren([homeRoute, ...modules.flatMap((module) => module.routes)]),
    context: { queryClient, permissions },
    ...(history && { history }),
  });

  return (
    <QueryClientProvider client={queryClient}>
      <ShellContext value={{ title, icon, menu, user }}>
        <RouterProvider router={router} />
      </ShellContext>
    </QueryClientProvider>
  );
}

const permissionActions = { UserAction: userPermissions, RoleAction: rolePermissions };

function FramedPage({ Frame }: { Frame: ComponentType<FrameProps> }) {
  const mayGrant = usePermission(grantPermission);
  const { user } = useShell();
  if (!user) {
    return (
      <PlainFrame header={<HomeLink />}>
        <Outlet />
      </PlainFrame>
    );
  }
  return (
    <IdentityPagesSlots value={mayGrant ? permissionActions : {}}>
      <Frame user={user}>
        <Outlet />
      </Frame>
    </IdentityPagesSlots>
  );
}

function UnknownPage() {
  const { user } = useShell();
  return (
    <div className="flex flex-col items-start gap-4">
      <h1 className="text-2xl font-semibold tracking-tight">This page does not exist.</h1>
      <Button asChild variant="outline">
        <Link to="/" reloadDocument={!user}>
          Back to the start
        </Link>
      </Button>
    </div>
  );
}
