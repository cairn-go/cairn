import { rootRoute, type UiModule } from "@cairn-go/module";
import { UserMenu } from "@cairn-go/account";
import { createMemoryHistory, createRoute, useParams } from "@tanstack/react-router";
import { render, screen, within } from "@testing-library/react";
import { BookOpen, Library } from "lucide-react";
import { createContext, useContext } from "react";
import { expect, test } from "vitest";
import {
  createApp,
  HomeLink,
  PlainFrame,
  SidebarFrame,
  useMenu,
  type FrameProps,
} from "./index.ts";

// An application with frames of its own: a library has a sidebar, with a way out, a breadcrumb and
// what its pages leave to the app; above the libraries, one entry is not worth a sidebar.

const Slot = createContext("nothing");
function Page() {
  return <h1>Filled with {useContext(Slot)}</h1>;
}
const libraries: UiModule = {
  routes: ["/libraries", "/libraries/$libraryId/loans", "/welcome"].map((path) =>
    createRoute({ getParentRoute: () => rootRoute, path, component: Page }),
  ),
  menu: [
    { label: "Libraries", icon: Library, to: "/libraries" },
    { label: "Loans", icon: BookOpen, to: "/libraries/$libraryId/loans" },
  ],
  publicPaths: ["/welcome"],
};

function Frame({ user, children }: FrameProps) {
  const { libraryId }: { libraryId?: string } = useParams({ strict: false });
  const above = useMenu({});
  if (libraryId === undefined) {
    const header = (
      <>
        <HomeLink />
        <UserMenu user={user} variant="header" />
      </>
    );
    return <PlainFrame header={header}>{children}</PlainFrame>;
  }
  if (libraryId === "closed") {
    return <SidebarFrame entries={above}>This library is closed.</SidebarFrame>;
  }
  return (
    <SidebarFrame
      aboveMenu={<a href="/libraries">All libraries</a>}
      bar={<p>Library {libraryId}</p>}
    >
      <Slot value="shelves">{children}</Slot>
    </SidebarFrame>
  );
}

const app = { title: "Shop", icon: "/icon.svg", modules: [libraries], Frame };
const ada = { id: "1", name: "Ada", email: "", permissions: [] };

function open(path: string) {
  const history = createMemoryHistory({ initialEntries: [path] });
  render(createApp(app, ada, history));
}

async function links() {
  const menu = within(await screen.findByRole("navigation", { name: "Main" }));
  return menu.getAllByRole("link").map((link) => link.textContent);
}

test("an application adds its own content to the sidebar, to the bar and around the page", async () => {
  open("/libraries/north/loans");

  expect(await links()).toEqual(["All libraries", "Loans"]);
  expect(within(screen.getByRole("banner")).getByText("Library north")).toBeInTheDocument();
  expect(screen.getByRole("heading", { name: "Filled with shelves" })).toBeInTheDocument();
});

test("an application gives some pages another frame, without a menu", async () => {
  open("/libraries");

  const header = within(await screen.findByRole("banner"));
  expect(header.getByRole("link", { name: "Shop" })).toHaveAttribute("href", "/");
  expect(header.getByRole("button", { name: "Ada account menu" })).toBeInTheDocument();
  expect(screen.getByRole("heading", { name: "Filled with nothing" })).toBeInTheDocument();
  expect(screen.queryByRole("navigation")).not.toBeInTheDocument();
});

test("an application chooses the entries, whatever the address", async () => {
  open("/libraries/closed/loans");

  expect(await links()).toEqual(["Libraries"]);
  expect(screen.getByRole("main")).toHaveTextContent("This library is closed.");
});

// It is made for a user, and there is none.
test("the pages open to everyone do not have the application's frame", async () => {
  const history = createMemoryHistory({ initialEntries: ["/welcome"] });
  render(createApp(app, undefined, history));

  expect(await screen.findByRole("heading", { name: "Filled with nothing" })).toBeInTheDocument();
  expect(screen.queryByRole("button")).not.toBeInTheDocument();
  expect(screen.getByRole("link", { name: "Shop" })).toBeInTheDocument();
});
