import { rootRoute } from "@cairn-go/module";
import { createRoute } from "@tanstack/react-router";
import { BooksPage } from "./pages/books-page.tsx";

export const booksRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/books",
  component: BooksPage,
});
