import { refuse, renderRoutes, server } from "@cairn-go/testkit";
import { screen } from "@testing-library/react";
import { http } from "msw";
import { expect, test } from "vitest";
import { routes } from "../../index.ts";
import { getOrdersGetListMockHandler } from "../api/orders.msw.ts";

const permissions = ["Orders.Orders"];

test("lists the orders", async () => {
  server.use(getOrdersGetListMockHandler({ items: [{ reference: "A-1" }] }));
  renderRoutes(routes, "/orders", { permissions });
  expect(await screen.findByText("A-1")).toBeInTheDocument();
});

test("says that the API refuses", async () => {
  server.use(http.get("*/orders", () => refuse(403, "Authorization:PermissionNotGranted")));
  renderRoutes(routes, "/orders", { permissions });
  expect(await screen.findByRole("alert")).toBeVisible();
});
