import { errorMessage } from "@cairn-go/client";
import { Alert, AlertDescription } from "@cairn-go/ui";
import { useBooksListTitles } from "../api/books.ts";
import { AddBookForm } from "../components/add-book-form.tsx";
import { errorMessages } from "../errors.ts";

export function BooksPage() {
  const titles = useBooksListTitles();

  return (
    <section className="flex max-w-md flex-col gap-6">
      <h1 id="catalogue" className="text-2xl font-semibold">
        Catalogue
      </h1>
      <AddBookForm />
      {titles.isError && (
        <Alert variant="destructive">
          <AlertDescription>{errorMessage(titles.error, errorMessages)}</AlertDescription>
        </Alert>
      )}
      {titles.data && (
        <ul aria-labelledby="catalogue" className="divide-y rounded-md border">
          {titles.data.map((title) => (
            <li key={title} className="px-4 py-2">
              {title}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
