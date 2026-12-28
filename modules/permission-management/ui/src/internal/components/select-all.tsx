import { Checkbox, Label } from "@cairn-go/ui";
import type { Selection } from "../tree.ts";

interface SelectAllProps {
  id: string;
  label: string;
  selection: Selection;
  onChange: (granted: string[]) => void;
}

/** Grants or revokes at once the permissions that the search finds. */
export function SelectAll({ id, label, selection: { isGranted, next }, onChange }: SelectAllProps) {
  return (
    <div className="flex items-center gap-2">
      <Checkbox
        id={id}
        checked={isGranted}
        disabled={next === undefined}
        onCheckedChange={() => {
          if (next) {
            onChange(next);
          }
        }}
      />
      <Label htmlFor={id}>{label}</Label>
    </div>
  );
}
