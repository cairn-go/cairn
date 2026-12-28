import { errorMessage, inputMessage } from "@cairn-go/client";
import { Button, Field, FieldError, FieldLabel, Input } from "@cairn-go/ui";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { getBooksListTitlesQueryKey, useBooksCreate } from "../api/books.ts";
import { BooksCreateBody } from "../api/books.zod.ts";
import { errorMessages } from "../errors.ts";

export function AddBookForm() {
  const queryClient = useQueryClient();
  const form = useForm({
    resolver: zodResolver(BooksCreateBody, { error: inputMessage }),
    defaultValues: { title: "" },
  });
  const create = useBooksCreate({
    mutation: {
      onSuccess: () => {
        form.reset();
        return queryClient.invalidateQueries({ queryKey: getBooksListTitlesQueryKey() });
      },
    },
  });
  const refusal =
    form.formState.errors.title?.message ??
    (create.isError ? errorMessage(create.error, errorMessages) : undefined);

  return (
    <form
      noValidate
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        void form.handleSubmit((data) => {
          create.mutate({ data });
        })(event);
      }}
    >
      <Field data-invalid={refusal !== undefined}>
        <FieldLabel htmlFor="title">Title</FieldLabel>
        <Input id="title" aria-invalid={refusal !== undefined} {...form.register("title")} />
        <FieldError>{refusal}</FieldError>
      </Field>
      <Button type="submit" className="self-start" disabled={create.isPending}>
        Add
      </Button>
    </form>
  );
}
