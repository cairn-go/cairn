# @cairn-go/shell

What every React app of a Cairn application has around its pages: the current user, the routes of the modules, the menu and the frame.

The application gives its modules, its title and its icon, in the script of its document, which has an element with the id `root`:

```tsx
import * as account from "@cairn-go/account";
import * as identity from "@cairn-go/identity";
import * as permissionManagement from "@cairn-go/permission-management";
import { start } from "@cairn-go/shell";
import * as books from "@acme/books";
import icon from "./icon.svg";
import "./styles.css";

await start({
  title: "Library",
  icon,
  modules: [books, identity, permissionManagement, account],
});
```

`start` loads the current user, whom it sends to sign in when there is none, and says when that fails. Then:

- the pages of the modules show in one frame, whose menu has what the user may open, in the order of the modules;
- the home page, `/`, leads to the first entry of the menu, and an unknown address says so;
- who may grant permissions opens them from the rows of the users and of the roles;
- the `publicPaths` of the modules show without a user, in a frame without a menu.

Import `@cairn-go/shell/styles.css` after the theme of `@cairn-go/ui`.

## Another frame

`Frame` replaces what is around the pages of a user: `SidebarFrame`, with content of the application, or another frame for some pages. It is a component of the application, which reads the address, and fills there the slots of its modules:

```tsx
function Frame({ user, children }: FrameProps) {
  const { shelfId } = useParams({ strict: false });
  if (shelfId === undefined) {
    return (
      <PlainFrame
        header={
          <>
            <HomeLink />
            <UserMenu user={user} variant="header" />
          </>
        }
      >
        {children}
      </PlainFrame>
    );
  }
  return (
    <SidebarFrame aboveMenu={<AllShelves />} bar={<ShelfName id={shelfId} />}>
      {children}
    </SidebarFrame>
  );
}

await start({ title: "Library", icon, modules, Frame });
```

- `SidebarFrame`: the menu in a sidebar, which reduces to icons and opens over the page on a phone. `aboveMenu` and `bar` are places for the application, and `entries` replaces those of the page.
- `PlainFrame`: no menu, and a `header` if there is one. `HomeLink` is the icon and the title of the application.
- `useMenu()`: the entries for the page shown, and `useMenu({})` those above every object.

## Tests

`createApp(app, user, history)` gives what `start` shows to a user, for Testing Library to render the whole app with `createMemoryHistory`.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
