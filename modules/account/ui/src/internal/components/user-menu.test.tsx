import { SidebarProvider } from "@cairn-go/ui";
import { render, screen } from "@testing-library/react";
import { userEvent } from "@testing-library/user-event";
import { expect, test } from "vitest";
import { UserMenu } from "../../index.ts";

const ada = { id: "1", name: "Ada Lovelace", email: "ada@example.com", permissions: [] };

function show() {
  render(
    <SidebarProvider>
      <UserMenu user={ada} />
    </SidebarProvider>,
  );
}

test("shows who is signed in", () => {
  show();

  const button = screen.getByRole("button", { name: /Ada Lovelace/ });
  expect(button).toHaveTextContent("ada@example.com");
});

// The browser has to follow the answer to the identity provider, which a call would not.
test("signs out by a form that the browser posts itself", async () => {
  const posted: (string | null)[] = [];
  const onSubmit = (event: SubmitEvent) => {
    event.preventDefault(); // jsdom does not leave the page
    const form = event.target as HTMLFormElement;
    posted.push(form.getAttribute("method"), form.getAttribute("action"));
  };
  document.addEventListener("submit", onSubmit);
  show();

  await userEvent.click(screen.getByRole("button", { name: /Ada Lovelace/ }));
  await userEvent.click(await screen.findByRole("menuitem", { name: "Sign out" }));
  document.removeEventListener("submit", onSubmit);

  expect(posted).toEqual(["post", "/auth/logout"]);
});

// Without a sidebar around it.
test("stands in the header of a page too", async () => {
  render(<UserMenu user={ada} variant="header" />);

  await userEvent.click(screen.getByRole("button", { name: "Ada Lovelace account menu" }));

  expect(await screen.findByText("ada@example.com")).toBeInTheDocument();
  expect(screen.getByRole("menuitem", { name: "Sign out" })).toBeInTheDocument();
});
