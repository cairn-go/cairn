import { expect, test, type Page } from "@playwright/test";

test("the page of a module of Cairn shows with its styles", async ({ page }) => {
  await openUsers(page);
  const styled = await look(page);
  expect(styled).toEqual({ title: "24px", table: "collapse", button: "flex" });

  // The same page without its styles, to know that the check above sees the difference.
  await page.route("**/*.css", (route) => route.abort());
  await openUsers(page);
  const bare = await look(page);
  expect(bare.title).not.toBe(styled.title);
  expect(bare.table).not.toBe(styled.table);
  expect(bare.button).not.toBe(styled.button);
});

// Each page has class names that only its own module uses: this finds the styles of one
// module missing, while those of the others are there.
for (const [module, address, heading] of [
  ["identity", "/admin/roles", "Roles"],
  ["permission-management", "/admin/permissions", "Permissions"],
  ["account", "/account/error?code=Account:SignInFailed", undefined],
] as const) {
  test(`every class name of a page of ${module}, and of its frame, has a style`, async ({
    page,
  }) => {
    await page.goto(address);
    await expect(
      heading
        ? page.getByRole("heading", { name: heading, level: 1, exact: true })
        : page.getByRole("alert"),
    ).toBeVisible();
    await page.waitForLoadState("networkidle");
    expect(await withoutStyle(page)).toEqual([]);
  });
}

test("the shop has a page of its own, on a table of its own", async ({ page }) => {
  await page.goto("/orders");
  await page.getByRole("textbox", { name: "Reference" }).fill("A-1");
  await page.getByRole("button", { name: "Place" }).click();
  await expect(page.getByRole("list", { name: "Orders" })).toContainText("A-1");
});

test("the home page leads to the first entry of the menu, and an unknown address says so", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Orders", level: 1 })).toBeVisible();
  await expect(page).toHaveURL(/\/orders$/);

  await page.goto("/nowhere");
  await expect(page.getByRole("heading", { name: "This page does not exist." })).toBeVisible();
  await page.getByRole("link", { name: "Back to the start" }).click();
  await expect(page.getByRole("heading", { name: "Orders", level: 1 })).toBeVisible();
});

test("the sidebar reduces to its icons, and stays so at the next visit", async ({ page }) => {
  await page.goto("/orders");
  const users = page.getByRole("link", { name: "Users" });
  const width = async () => (await users.boundingBox())?.width ?? 0;
  await expect.poll(width).toBeGreaterThan(150);

  await page.getByRole("banner").getByRole("button", { name: "Toggle Sidebar" }).click();
  await expect.poll(width).toBeLessThan(50);

  await page.reload();
  await expect(users).toBeVisible();
  await expect.poll(width).toBeLessThan(50);
});

test("on a phone, the sidebar opens over the page, and a link closes it", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/orders");
  await expect(page.getByRole("heading", { name: "Orders", level: 1 })).toBeVisible();
  await expect(page.getByRole("link", { name: "Users" })).toBeHidden();

  await page.getByRole("button", { name: "Toggle Sidebar" }).click();
  await page.getByRole("dialog").getByRole("link", { name: "Users" }).click();

  await expect(page.getByRole("heading", { name: "Users", level: 1 })).toBeVisible();
  await expect(page.getByRole("dialog")).toBeHidden();
});

test("who may grant permissions opens those of a user from their row", async ({ page }) => {
  await openUsers(page);
  await page.getByRole("button", { name: "Permissions of Ada Lovelace" }).click();
  await expect(page.getByRole("dialog", { name: /Ada Lovelace/ })).toBeVisible();
});

/** Opens the page of the users of identity, by way of the sign-in. */
async function openUsers(page: Page) {
  await page.goto("/admin/users");
  const users = page.getByRole("table", { name: "Users" });
  await expect(users.getByRole("row").filter({ hasText: "ada@example.com" })).toBeVisible();
  await expect(page).toHaveURL(/\/admin\/users$/);
}

/** What the browser makes of a title of the page, and of two components of the theme. */
function look(page: Page) {
  return page.evaluate(() => {
    const style = (selector: string) => {
      const element = document.querySelector(selector);
      if (!element) {
        throw new Error(`the page has no ${selector}`);
      }
      return getComputedStyle(element);
    };
    return {
      title: style("h1").fontSize,
      table: style("table").borderCollapse,
      button: style("table button").display.replace("inline-", ""),
    };
  });
}

/** The class names of the page that no style sheet knows. */
function withoutStyle(page: Page) {
  return page.evaluate(() => {
    const selectors: string[] = [];
    const read = (rules: CSSRuleList) => {
      for (const rule of rules) {
        if (rule instanceof CSSStyleRule) {
          selectors.push(rule.selectorText);
        }
        if ("cssRules" in rule) {
          read(rule.cssRules as CSSRuleList);
        }
      }
    };
    for (const sheet of document.styleSheets) {
      read(sheet.cssRules);
    }
    const known = selectors.join("\n");
    // Names that other elements refer to, and those of the icons, have no style.
    const marker = /^(group|peer)(\/|$)|^lucide/;
    const names = new Set(
      [...document.querySelectorAll("#root *")].flatMap((element) => [...element.classList]),
    );
    return [...names].filter(
      (name) => !marker.test(name) && !known.includes(`.${CSS.escape(name)}`),
    );
  });
}
