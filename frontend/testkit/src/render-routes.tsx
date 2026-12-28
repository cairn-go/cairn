import { rootRoute } from "@cairn-go/module";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createMemoryHistory,
  createRouter,
  RouterProvider,
  type AnyRoute,
  type RouterHistory,
} from "@tanstack/react-router";
import { render, type RenderResult } from "@testing-library/react";

/** Written out: the type of a router that TypeScript infers names a package that nobody installs. */
type ModuleRouter = ReturnType<
  typeof createRouter<typeof rootRoute, "never", false, RouterHistory>
>;

/**
 * Renders a module's page as the app does, without the app: its routes at this
 * path, for a user with these permissions. A failed call is not tried again.
 */
export function renderRoutes(
  routes: readonly AnyRoute[],
  path: string,
  { permissions = [] }: { permissions?: readonly string[] } = {},
): RenderResult & { router: ModuleRouter } {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  rootRoute.addChildren([...routes]);
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: [path] }),
    context: { queryClient, permissions: new Set(permissions) },
  });
  const view = render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { ...view, router };
}
