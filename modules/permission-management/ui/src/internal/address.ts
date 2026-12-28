import { useNavigate, useSearch } from "@tanstack/react-router";
import { z } from "zod";

/** The router reads `?userSearch=42` as a number. */
const text = z.coerce.string().default("");

const pageAddress = z.object({
  roleSearch: text,
  userSearch: text,
  userPage: z.coerce.number().int().min(1).catch(1),
  /** The role or the user, by its id, whose permissions show at once. */
  role: z.string().optional().catch(undefined),
  user: z.string().optional().catch(undefined),
});

type PageAddress = z.infer<typeof pageAddress>;

/** What the address of the page holds, and how to change a part of it. */
export function usePageAddress() {
  const address = pageAddress.parse(useSearch({ strict: false }));
  const navigate = useNavigate();

  /** With `replace`, the back button does not come back to the address before. */
  function change(changes: Partial<PageAddress>, { replace = false } = {}) {
    const { roleSearch, userSearch, userPage, role, user } = { ...address, ...changes };
    void navigate({
      to: "/admin/permissions",
      search: {
        ...(roleSearch !== "" && { roleSearch }),
        ...(userSearch !== "" && { userSearch }),
        ...(userPage > 1 && { userPage }),
        ...(role !== undefined && { role }),
        ...(user !== undefined && { user }),
      },
      replace,
    });
  }
  return { address, change };
}
