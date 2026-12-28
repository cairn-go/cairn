import { Check, ChevronsUpDown } from "lucide-react";
import { useRef, useState, type ComponentType, type ReactNode, type RefObject } from "react";
import { Button } from "./button.tsx";
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
} from "./command.tsx";

interface SwitcherProps {
  /** The button, to give it the focus back after a dialog that an action opens. */
  ref: RefObject<HTMLButtonElement | null>;
  /** Names the button and its dialog, such as "Switch shelf". */
  label: string;
  description: string;
  placeholder: string;
  /** The title of the items. */
  heading: string;
  /** What to say when no item matches the search. */
  empty: string;
  items: readonly { id: string; name: string; logo: ReactNode }[];
  currentId: string;
  onChoose: (id: string) => void;
  /** What else to do from there. */
  actions: readonly { label: string; icon: ComponentType; onSelect: () => void }[];
}

/** Goes from the thing that a page is about to another one, which the user can search. */
export function Switcher({
  ref,
  label,
  description,
  placeholder,
  heading,
  empty,
  items,
  currentId,
  onChoose,
  actions,
}: SwitcherProps) {
  const [open, setOpen] = useState(false);
  // What an action opens takes the focus.
  const isActing = useRef(false);

  return (
    <>
      <Button
        ref={ref}
        variant="ghost"
        size="icon"
        className="size-7"
        aria-label={label}
        aria-haspopup="dialog"
        onClick={() => {
          isActing.current = false;
          setOpen(true);
        }}
      >
        <ChevronsUpDown />
      </Button>
      <CommandDialog
        open={open}
        onOpenChange={setOpen}
        title={label}
        description={description}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          if (!isActing.current) {
            ref.current?.focus();
          }
        }}
      >
        <CommandInput placeholder={placeholder} />
        <CommandList>
          <CommandEmpty>{empty}</CommandEmpty>
          <CommandGroup heading={heading}>
            {items.map(({ id, name, logo }) => (
              <CommandItem
                key={id}
                value={id}
                keywords={[name]}
                onSelect={() => {
                  setOpen(false);
                  onChoose(id);
                }}
              >
                {logo}
                <span className="min-w-0 truncate">{name}</span>
                {id === currentId && (
                  <>
                    <span className="sr-only">(current)</span>
                    <Check className="ml-auto" />
                  </>
                )}
              </CommandItem>
            ))}
          </CommandGroup>
          <CommandSeparator />
          <CommandGroup>
            {actions.map(({ label, icon: Icon, onSelect }) => (
              <CommandItem
                key={label}
                onSelect={() => {
                  isActing.current = true;
                  setOpen(false);
                  onSelect();
                }}
              >
                <Icon />
                <span>{label}</span>
              </CommandItem>
            ))}
          </CommandGroup>
        </CommandList>
      </CommandDialog>
    </>
  );
}
