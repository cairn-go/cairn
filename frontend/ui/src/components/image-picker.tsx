import { Upload, X } from "lucide-react";
import { useRef } from "react";
import { Button } from "./button.tsx";
import { Field, FieldDescription, FieldError, FieldLabel } from "./field.tsx";
import { ImagePreview } from "./image-preview.tsx";

interface ImagePickerProps {
  id: string;
  label: string;
  /** The media types to offer, as in the `accept` of a file field. */
  accept: string;
  /** Which images are accepted. */
  description: string;
  /** Why the last one was refused. */
  error?: string | undefined;
  file: File | undefined;
  onChange: (file: File | undefined) => void;
  disabled?: boolean;
}

/** Chooses an image and shows it, for a form to send it later. */
export function ImagePicker({
  id,
  label,
  accept,
  description,
  error,
  file,
  onChange,
  disabled,
}: ImagePickerProps) {
  const input = useRef<HTMLInputElement>(null);
  const button = useRef<HTMLButtonElement>(null);

  return (
    <Field data-invalid={error !== undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <div className="flex flex-wrap items-center gap-3">
        {file && (
          <div className="relative size-12 shrink-0 overflow-hidden rounded-lg border bg-primary/10">
            <ImagePreview file={file} className="size-full object-cover" />
            <button
              type="button"
              aria-label="Remove the image"
              className="absolute top-0.5 right-0.5 rounded-full bg-background/80 p-0.5 text-muted-foreground hover:text-foreground"
              disabled={disabled}
              onClick={() => {
                onChange(undefined);
                // This button goes away.
                button.current?.focus();
              }}
            >
              <X className="size-3" />
            </button>
          </div>
        )}
        <Button
          ref={button}
          type="button"
          variant="outline"
          size="sm"
          // Not the red of a refused file, which the field gives to its texts.
          className="text-foreground"
          aria-describedby={`${id}-rules`}
          disabled={disabled}
          onClick={() => input.current?.click()}
        >
          <Upload />
          {file ? "Change the image" : "Choose an image"}
        </Button>
        <input
          ref={input}
          id={id}
          type="file"
          accept={accept}
          className="hidden"
          disabled={disabled}
          onChange={({ target }) => {
            const chosen = target.files?.[0];
            if (chosen) {
              onChange(chosen);
            }
            // The same file may be chosen again, once it is corrected.
            target.value = "";
          }}
        />
        <FieldDescription id={`${id}-rules`} className="text-xs">
          {description}
        </FieldDescription>
      </div>
      <FieldError>{error}</FieldError>
    </Field>
  );
}
