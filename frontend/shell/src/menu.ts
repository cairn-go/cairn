import type { MenuEntry } from "@cairn-go/module";

/**
 * The entries for a page whose address has these parameters, with their links: of those whose
 * parameters it all gives, the ones that need the most. So the pages of an object show its own
 * menu, and a parameter that no entry names changes nothing.
 */
export function entriesAt(
  menu: readonly MenuEntry[],
  params: Readonly<Record<string, string | undefined>>,
): readonly MenuEntry[] {
  const possible = menu
    .map((entry) => ({ entry, names: parametersOf(entry.to) }))
    .filter(({ names }) => names.every((name) => params[name] !== undefined));
  const most = Math.max(0, ...possible.map(({ names }) => names.length));
  return possible
    .filter(({ names }) => names.length === most)
    .map(({ entry }) => ({
      ...entry,
      to: entry.to
        .split("/")
        .map((part) =>
          part.startsWith("$") ? encodeURIComponent(params[part.slice(1)] ?? "") : part,
        )
        .join("/"),
    }));
}

function parametersOf(path: string) {
  return path
    .split("/")
    .filter((part) => part.startsWith("$"))
    .map((part) => part.slice(1));
}
