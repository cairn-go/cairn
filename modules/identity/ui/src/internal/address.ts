import { useNavigate, useSearch } from "@tanstack/react-router";
import { z } from "zod";

/** The router reads `?search=42` as a number. */
const listAddress = z.object({
  search: z.coerce.string().default(""),
  page: z.coerce.number().int().min(1).catch(1),
});

/**
 * The search and the page of a list, which its address holds: a reload, the back button
 * and a shared link find them again.
 */
export function useListAddress() {
  const { search, page } = listAddress.parse(useSearch({ strict: false }));
  const navigate = useNavigate();

  return {
    search,
    page,
    /** Starts at the first page, and takes the place of the last search in the history. */
    onSearch: (text: string) => {
      void navigate({ to: ".", search: text === "" ? {} : { search: text }, replace: true });
    },
    onPage: (next: number) => {
      void navigate({
        to: ".",
        search: { ...(search !== "" && { search }), ...(next > 1 && { page: next }) },
      });
    },
  };
}
