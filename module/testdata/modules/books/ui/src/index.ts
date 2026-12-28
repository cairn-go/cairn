import type { MenuEntry } from "@cairn-go/module";
import { BookOpen } from "lucide-react";
import { booksRoute } from "./internal/routes.ts";

export const routes = [booksRoute];

export const menu: MenuEntry[] = [{ label: "Books", icon: BookOpen, to: "/books" }];
