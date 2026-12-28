import { cn } from "cn";
import { Trash2, Upload, X } from "lucide-react";
import { useId, useRef, useState, type ReactNode } from "react";
import { Button } from "./button.tsx";
import { FieldDescription, FieldError } from "./field.tsx";
import { ImagePreview } from "./image-preview.tsx";

interface ImageSettingProps {
  /** What the image is, as said in a sentence: "cover". */
  name: string;
  /** Shows the saved image, or what stands for it, in a square of 4 rem. */
  children: ReactNode;
  /** Whether an image is saved, which can be removed. */
  hasImage: boolean;
  /** The media types to offer, as in the `accept` of a file field. */
  accept: string;
  /** Which images are accepted. */
  description: string;
  /** Why a file is not worth sending, if it is not. */
  refusalOf: (file: File) => string | undefined;
  /** Done once the new image is the one of `children`. */
  onSave: (file: File) => Promise<unknown>;
  onRemove: () => Promise<unknown>;
  /** Says why `onSave` or `onRemove` was rejected. */
  explain: (error: unknown) => string;
}

/** Changes an image: one is dropped or chosen, shown, then saved. */
export function ImageSetting({
  name,
  children,
  hasImage,
  accept,
  description,
  refusalOf,
  onSave,
  onRemove,
  explain,
}: ImageSettingProps) {
  const rules = useId();
  const zone = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const chooseButton = useRef<HTMLButtonElement>(null);
  const [file, setFile] = useState<File>();
  const [refusal, setRefusal] = useState<string>();
  const [doing, setDoing] = useState<"saving" | "removing">();
  const [done, setDone] = useState<string>();
  const [isDraggedOver, setIsDraggedOver] = useState(false);
  const isEmpty = !file && !hasImage;

  function choose(chosen: File | undefined) {
    if (!chosen || doing) {
      return;
    }
    const reason = refusalOf(chosen);
    setDone(undefined);
    setRefusal(reason);
    if (reason === undefined) {
      setFile(chosen);
    }
  }

  /** The button that has the focus is about to go away, unless the user has left it. */
  function keepFocus() {
    if (zone.current?.contains(document.activeElement)) {
      chooseButton.current?.focus();
    }
  }

  async function change(kind: "saving" | "removing", call: () => Promise<unknown>) {
    if (doing) {
      return;
    }
    setDoing(kind);
    setDone(undefined);
    setRefusal(undefined);
    try {
      await call();
      keepFocus();
      setFile(undefined);
      setDone(kind === "saving" ? "Saved." : "Removed.");
    } catch (error) {
      setRefusal(explain(error));
    } finally {
      setDoing(undefined);
    }
  }

  // Not disabled while it waits: a button would lose the keyboard's focus.
  const waiting = { "aria-disabled": doing !== undefined, className: "aria-disabled:opacity-50" };
  return (
    <div
      ref={zone}
      className={cn(
        "flex flex-col gap-3 rounded-lg",
        isDraggedOver && "ring-2 ring-primary ring-offset-4 ring-offset-card",
      )}
      onDragOver={(event) => {
        event.preventDefault();
        setIsDraggedOver(!doing);
      }}
      onDragLeave={(event) => {
        // Not when it goes from one part of the zone to another.
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
          setIsDraggedOver(false);
        }
      }}
      onDrop={(event) => {
        event.preventDefault();
        setIsDraggedOver(false);
        choose(event.dataTransfer.files[0]);
      }}
    >
      <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
        {file ? (
          <span className="flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-lg border border-border/40 bg-muted/40">
            <ImagePreview file={file} className="size-full object-contain p-1" />
          </span>
        ) : (
          children
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <div className="flex flex-wrap items-center gap-2">
            {file && (
              <Button
                size="sm"
                {...waiting}
                onClick={() => void change("saving", () => onSave(file))}
              >
                Save the {name}
              </Button>
            )}
            {/* The same button in every state, for the focus to come back to it. */}
            <Button
              ref={chooseButton}
              variant="outline"
              size="sm"
              aria-describedby={rules}
              {...waiting}
              className={cn(
                // Its size must not change little by little from one state to the next.
                "transition-colors aria-disabled:opacity-50",
                isEmpty &&
                  "h-auto flex-1 flex-col border-2 border-dashed py-4 whitespace-normal shadow-none",
              )}
              onClick={() => {
                if (!doing) {
                  input.current?.click();
                }
              }}
            >
              <Upload />
              {isEmpty ? "Choose an image, or drop it here" : `Change the ${name}`}
            </Button>
            {file && (
              <Button
                variant="outline"
                size="sm"
                {...waiting}
                onClick={() => {
                  if (!doing) {
                    keepFocus();
                    setFile(undefined);
                    setRefusal(undefined);
                  }
                }}
              >
                <X />
                Cancel
              </Button>
            )}
            {!file && (hasImage || doing === "removing") && (
              <Button
                variant="outline"
                size="sm"
                {...waiting}
                onClick={() => void change("removing", onRemove)}
              >
                <Trash2 />
                Remove the {name}
              </Button>
            )}
          </div>
          <FieldDescription id={rules} className="text-xs">
            {description}
            {!isEmpty && " You can also drop it here."}
          </FieldDescription>
        </div>
      </div>
      <input
        ref={input}
        aria-label={`File of the ${name}`}
        type="file"
        accept={accept}
        className="hidden"
        onChange={({ target }) => {
          choose(target.files?.[0]);
          // The same file may be chosen again, once it is corrected.
          target.value = "";
        }}
      />
      {/* Always there, for a screen reader to say what changes. Empty, it takes no room. */}
      <p role="status" className="text-sm wrap-anywhere text-muted-foreground empty:-mt-3">
        {file ? (doing ? `Saving ${file.name}…` : `${file.name} is not saved yet.`) : done}
      </p>
      <FieldError>{refusal}</FieldError>
    </div>
  );
}
