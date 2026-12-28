import type { MenuEntry } from "@cairn-go/module";
import { ShoppingCart } from "lucide-react";
import { ordersRoute } from "./internal/routes.ts";

export const routes = [ordersRoute];

export const menu: MenuEntry[] = [
  { label: "Orders", icon: ShoppingCart, to: "/orders", permission: "Orders.Orders" },
];
