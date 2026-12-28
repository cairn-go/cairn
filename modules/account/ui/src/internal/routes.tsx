import { rootRoute } from "@cairn-go/module";
import { createRoute } from "@tanstack/react-router";
import { z } from "zod";
import { ErrorPage } from "./pages/error-page.tsx";

/** Where the server sends the browser when signing in or out fails. */
export const errorPath = "/account/error";

const errorSearch = z.object({ code: z.string().catch("") });

export const errorRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: errorPath,
  // Parsed here and not by the route, which only knows the type of its search in an app.
  component: () => <ErrorPage code={errorSearch.parse(errorRoute.useSearch()).code} />,
});
