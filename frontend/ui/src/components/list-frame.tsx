import { useState, type ReactNode } from "react";
import { Button } from "./button.tsx";
import { ErrorAlert } from "./error-alert.tsx";

interface ListFrameProps {
  /** Above the list: its search, and what else acts on it. */
  toolbar: ReactNode;
  /** Why the list could not be read. */
  error?: string | undefined;
  /** How many items the search finds, on every page. Unknown until the list is read. */
  total: number | undefined;
  /** Which page shows, from 1. Without it, the list shows everything. */
  pages?: {
    page: number;
    size: number;
    /** Whether the rows and the total are still those of before, until this page is read. */
    isLoading: boolean;
    onChange: (page: number) => void;
  };
  /** Said when the search finds nothing, such as "No book was found.". */
  empty: string;
  /** The table. */
  children: ReactNode;
}

/** The frame of a list: its search, its table, how many items there are, and its pages. */
export function ListFrame({ toolbar, error, total, pages, empty, children }: ListFrameProps) {
  // The page that the rows are from.
  const [shownPage, setShownPage] = useState(pages?.page ?? 1);
  if (pages && !pages.isLoading && pages.page !== shownPage) {
    setShownPage(pages.page);
  }
  const skipped = pages ? (shownPage - 1) * pages.size : 0;
  // An address may name a page after the last one.
  const isBeyond = total !== undefined && total > 0 && skipped >= total;

  return (
    <div className="min-w-0 overflow-hidden rounded-md border bg-background">
      <div className="flex flex-col gap-3 border-b p-4 sm:flex-row sm:items-center sm:justify-between">
        {toolbar}
      </div>
      {error !== undefined && (
        <div className="p-4">
          <ErrorAlert>{error}</ErrorAlert>
        </div>
      )}
      {total === 0 || isBeyond ? (
        <p className="flex min-h-32 items-center justify-center p-4 text-center text-sm text-muted-foreground">
          {isBeyond ? "There is nothing on this page." : empty}
        </p>
      ) : (
        <div className="[&_tr>*:first-child]:pl-4 [&_tr>*:last-child]:pr-4">{children}</div>
      )}
      <div className="flex min-h-14 flex-col justify-center gap-3 border-t px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
        <p role="status" className="text-sm text-muted-foreground">
          {total !== undefined && countOf(total, skipped, pages?.size ?? total)}
        </p>
        {pages && total !== undefined && (
          <Pages
            page={pages.page}
            onChange={pages.onChange}
            last={Math.max(1, Math.ceil(total / pages.size))}
          />
        )}
      </div>
    </div>
  );
}

function countOf(total: number, skipped: number, size: number) {
  if (skipped >= total) {
    return `Showing 0 of ${String(total)}`;
  }
  const last = Math.min(skipped + size, total);
  return `Showing ${String(skipped + 1)}–${String(last)} of ${String(total)}`;
}

interface PagesProps {
  page: number;
  last: number;
  onChange: (page: number) => void;
}

function Pages({ page, last, onChange }: PagesProps) {
  return (
    <nav aria-label="Pages" className="flex items-center gap-2">
      <Button
        variant="outline"
        size="sm"
        disabled={page <= 1}
        onClick={() => {
          onChange(Math.min(page - 1, last));
        }}
      >
        Previous
      </Button>
      <Button
        variant="outline"
        size="sm"
        disabled={page >= last}
        onClick={() => {
          onChange(page + 1);
        }}
      >
        Next
      </Button>
    </nav>
  );
}
