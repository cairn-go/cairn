import { requirePermission, rootRoute } from "@cairn-go/module";
import { createRoute } from "@tanstack/react-router";
import { OrdersPage } from "./pages/orders-page.tsx";

export const ordersRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/orders",
  beforeLoad: requirePermission("Orders.Orders"),
  component: OrdersPage,
});
