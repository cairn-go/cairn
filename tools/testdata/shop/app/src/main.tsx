import * as account from "@cairn-go/account";
import { createQueryClient } from "@cairn-go/client";
import * as identity from "@cairn-go/identity";
import { rootRoute, type UiModule } from "@cairn-go/module";
import * as permissionManagement from "@cairn-go/permission-management";
import * as orders from "@shop/orders";
import { QueryClientProvider } from "@tanstack/react-query";
import { createRouter, Link, Outlet, RouterProvider } from "@tanstack/react-router";
import { createRoot } from "react-dom/client";
import "./styles.css";

const modules: readonly UiModule[] = [orders, identity, permissionManagement, account];

const isPublic = modules.some(({ publicPaths }) => publicPaths?.includes(location.pathname));
const user = isPublic ? undefined : await account.loadCurrentUser();
// Without a user, the browser is leaving for the sign-in.
if (isPublic || user) {
  const permissions = new Set(user?.permissions);
  const queryClient = createQueryClient();
  const menu = modules
    .flatMap((module) => module.menu)
    .filter(({ permission }) => permission === undefined || permissions.has(permission));
  rootRoute.update({
    component: () => (
      <>
        <nav aria-label="Main">
          {menu.map(({ to, label }) => (
            <Link key={to} to={to}>
              {label}
            </Link>
          ))}
          {user && <account.UserMenu user={user} variant="header" />}
        </nav>
        <main>
          <Outlet />
        </main>
      </>
    ),
  });
  const router = createRouter({
    routeTree: rootRoute.addChildren(modules.flatMap((module) => module.routes)),
    context: { queryClient, permissions },
  });
  const root = document.getElementById("root");
  if (!root) {
    throw new Error("index.html has no root element");
  }
  createRoot(root).render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
}
