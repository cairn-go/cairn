import {
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  SidebarMenuButton,
} from "@cairn-go/ui";
import { LogOut } from "lucide-react";
import { useRef } from "react";
import type { CurrentUser } from "../current-user.ts";

interface UserMenuProps {
  user: CurrentUser;
  /** Where it stands: the foot of a sidebar, or the header of a page without one. */
  variant?: "sidebar" | "header";
}

/** Shows who is signed in, and signs them out. */
export function UserMenu({ user, variant = "sidebar" }: UserMenuProps) {
  const signOut = useRef<HTMLFormElement>(null);
  const isHeader = variant === "header";
  const initials = user.name.slice(0, 2).toUpperCase();
  return (
    <>
      {/* A form and not a call of the API: the browser follows the answer to the identity
          provider, to end the session there too. It is outside of the menu, which goes
          away when it closes. */}
      <form ref={signOut} method="post" action="/auth/logout" hidden />
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          {isHeader ? (
            <Button variant="ghost" className="px-2" aria-label={`${user.name} account menu`}>
              <span
                aria-hidden
                className="flex size-7 items-center justify-center rounded-full bg-muted text-xs font-medium"
              >
                {initials}
              </span>
              <span className="hidden max-w-48 truncate sm:inline">{user.name}</span>
            </Button>
          ) : (
            <SidebarMenuButton size="lg" tooltip={user.name}>
              <span
                aria-hidden
                className="flex aspect-square size-8 items-center justify-center rounded-lg bg-sidebar-accent text-xs font-medium text-sidebar-accent-foreground"
              >
                {initials}
              </span>
              <span className="grid flex-1 text-left text-sm leading-tight">
                <span className="truncate font-medium">{user.name}</span>
                {user.email && <span className="truncate text-xs">{user.email}</span>}
              </span>
            </SidebarMenuButton>
          )}
        </DropdownMenuTrigger>
        <DropdownMenuContent
          side={isHeader ? "bottom" : "top"}
          align={isHeader ? "end" : "start"}
          className="w-56"
        >
          <DropdownMenuLabel className="flex flex-col gap-0.5 font-normal">
            <span className="truncate text-sm font-medium">{user.name}</span>
            {user.email && (
              <span className="truncate text-xs text-muted-foreground">{user.email}</span>
            )}
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            variant="destructive"
            onSelect={() => {
              signOut.current?.requestSubmit();
            }}
          >
            <LogOut />
            Sign out
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </>
  );
}
