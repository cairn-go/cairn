import { Pencil } from "lucide-react";
import { useId, useRef, useState } from "react";
import { Button } from "./button.tsx";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "./dialog.tsx";
import { Field, FieldError, FieldLabel } from "./field.tsx";
import { Input } from "./input.tsx";

interface RenameDialogProps {
  /** What is renamed, such as "Rename the book". */
  title: string;
  description: string;
  /** The present name. */
  name: string;
  /** Why a name is not worth sending, if it is not. */
  refusalOf: (name: string) => string | undefined;
  /** Done once the page shows the new name. */
  onSave: (name: string) => Promise<unknown>;
  /** Says why `onSave` was rejected. */
  explain: (error: unknown) => string;
}

/** A button that opens a dialog to change a name, which stays open while it saves. */
export function RenameDialog({ title, description, ...form }: RenameDialogProps) {
  const [open, setOpen] = useState(false);
  const [isSaving, setIsSaving] = useState(false);

  return (
    <Dialog open={open} isSaving={isSaving} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          <Pencil />
          Rename
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <RenameForm
          {...form}
          isSaving={isSaving}
          onSaving={setIsSaving}
          onDone={() => {
            setOpen(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

interface RenameFormProps extends Omit<RenameDialogProps, "title" | "description"> {
  isSaving: boolean;
  onSaving: (isSaving: boolean) => void;
  onDone: () => void;
}

function RenameForm({
  name,
  refusalOf,
  onSave,
  explain,
  isSaving,
  onSaving,
  onDone,
}: RenameFormProps) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [typed, setTyped] = useState(name);
  // Once a name was refused, the message follows what the user types.
  const [isChecked, setIsChecked] = useState(false);
  const [failure, setFailure] = useState<string>();
  const refusal = (isChecked ? refusalOf(typed) : undefined) ?? failure;

  async function save() {
    setIsChecked(true);
    if (refusalOf(typed) !== undefined) {
      input.current?.focus();
      return;
    }
    setFailure(undefined);
    onSaving(true);
    try {
      await onSave(typed);
      onDone();
    } catch (error) {
      setFailure(explain(error));
    } finally {
      onSaving(false);
    }
  }

  return (
    <form
      noValidate
      className="flex flex-col gap-6"
      onSubmit={(event) => {
        event.preventDefault();
        if (!isSaving) {
          void save();
        }
      }}
    >
      <Field data-invalid={refusal !== undefined}>
        <FieldLabel htmlFor={id}>Name</FieldLabel>
        <Input
          ref={input}
          id={id}
          autoComplete="off"
          aria-invalid={refusal !== undefined}
          readOnly={isSaving}
          value={typed}
          onChange={(event) => {
            setTyped(event.target.value);
          }}
        />
        <FieldError>{refusal}</FieldError>
      </Field>
      <DialogFooter>
        <DialogClose asChild>
          <Button variant="outline" disabled={isSaving}>
            Cancel
          </Button>
        </DialogClose>
        <Button type="submit" disabled={isSaving}>
          Save
        </Button>
      </DialogFooter>
    </form>
  );
}
