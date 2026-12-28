import { UserMenu, type CurrentUser } from "@cairn-go/account";
import type { MenuEntry } from "@cairn-go/module";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
  wasSidebarOpen,
} from "@cairn-go/ui";
import { Link, useLocation, useParams } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { entriesAt } from "./menu.ts";
import { useShell } from "./shell.ts";

/**
 * The entries of the menu that the user may open, for the page shown, or for one whose address
 * has these parameters: `useMenu({})` gives those above every object.
 */
export function useMenu(params?: Readonly<Record<string, string>>): readonly MenuEntry[] {
  const { menu } = useShell();
  const ofThePage: Record<string, string | undefined> = useParams({ strict: false });
  return entriesAt(menu, params ?? ofThePage);
}

/** What a frame of the application gets. */
export interface FrameProps {
  user: CurrentUser;
  /** The page. */
  children: ReactNode;
}

interface SidebarFrameProps {
  /** Those of the page by default, as `useMenu()` gives them. */
  entries?: readonly MenuEntry[];
  /** At the top of the menu, such as the way out of what its entries are about. */
  aboveMenu?: ReactNode;
  /** In the bar above the page, beside the button of the sidebar, such as a breadcrumb. */
  bar?: ReactNode;
  children: ReactNode;
}

/**
 * The menu in a sidebar, which reduces to icons and opens over the page on a phone, and a bar above
 * the page. It is the frame of an app that chooses none.
 */
export function SidebarFrame({ entries, aboveMenu, bar, children }: SidebarFrameProps) {
  const ofThePage = useMenu();
  return (
    <SidebarProvider defaultOpen={wasSidebarOpen()}>
      <AppSidebar entries={entries ?? ofThePage} aboveMenu={aboveMenu} />
      <SidebarInset className="min-w-0">
        <header className="flex h-16 shrink-0 items-center gap-2 border-b px-4 transition-[width,height] ease-linear group-has-data-[collapsible=icon]/sidebar-wrapper:h-12">
          <SidebarTrigger className="-ml-1" />
          {bar}
        </header>
        <main className="p-4 sm:p-6 lg:p-8">{children}</main>
      </SidebarInset>
    </SidebarProvider>
  );
}

interface PlainFrameProps {
  /** Above the page, from one side to the other. */
  header?: ReactNode;
  children: ReactNode;
}

/** A frame without a menu. That of the pages open to everyone has the way home in its header. */
export function PlainFrame({ header, children }: PlainFrameProps) {
  return (
    <div className="mx-auto w-full max-w-7xl px-4 py-6 sm:px-6 lg:px-8">
      {header && <header className="mb-8 flex items-center justify-between gap-4">{header}</header>}
      <main>{children}</main>
    </div>
  );
}

/** The icon and the name of the application, which lead to its home page. */
export function HomeLink() {
  const { title, icon, user } = useShell();
  return (
    // Without a user, the app has to start again to know who they are.
    <Link to="/" reloadDocument={!user} className="flex items-center gap-2 font-medium">
      <img src={icon} alt="" className="size-8" />
      {title}
    </Link>
  );
}

interface AppSidebarProps {
  entries: readonly MenuEntry[];
  aboveMenu: ReactNode;
}

function AppSidebar({ entries, aboveMenu }: AppSidebarProps) {
  const { title, icon, user } = useShell();
  const { setOpenMobile } = useSidebar();
  const path = useLocation({ select: ({ pathname }) => pathname });
  // On a phone, the sidebar covers the page that the link leads to.
  const close = () => {
    setOpenMobile(false);
  };
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton asChild size="lg" tooltip={title}>
              <Link to="/" onClick={close}>
                <img src={icon} alt="" className="size-8" />
                <span className="truncate font-medium">{title}</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <nav aria-label="Main">
          {aboveMenu}
          {[...Map.groupBy(entries, ({ group }) => group)].map(([group, ofGroup]) => (
            <SidebarGroup key={group ?? ""}>
              {group !== undefined && <SidebarGroupLabel>{group}</SidebarGroupLabel>}
              <SidebarGroupContent>
                <SidebarMenu aria-label={group}>
                  {ofGroup.map(({ label, icon: Icon, to, badge: Badge }) => (
                    <SidebarMenuItem key={to}>
                      <SidebarMenuButton
                        asChild
                        isActive={path === to || path.startsWith(`${to}/`)}
                        tooltip={label}
                      >
                        <Link to={to} onClick={close}>
                          <Icon />
                          <span>{label}</span>
                        </Link>
                      </SidebarMenuButton>
                      {Badge && <Badge />}
                    </SidebarMenuItem>
                  ))}
                </SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          ))}
        </nav>
      </SidebarContent>
      <SidebarFooter>
        <SidebarMenu>
          <SidebarMenuItem>{user && <UserMenu user={user} />}</SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  );
}
