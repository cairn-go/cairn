import { Search } from "lucide-react";
import { Input } from "./input.tsx";

interface SearchInputProps {
  /** What it searches, such as "Search books". */
  label: string;
  value: string;
  maxLength?: number | undefined;
  onChange: (text: string) => void;
}

/** Searches a list that is all there, at each letter. For a call or an address: LiveSearch. */
export function SearchInput({ label, value, maxLength, onChange }: SearchInputProps) {
  return (
    <div className="relative w-full sm:w-80">
      <Search
        aria-hidden
        className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
      />
      <Input
        type="search"
        aria-label={label}
        placeholder={label}
        className="pl-9"
        value={value}
        maxLength={maxLength}
        onChange={(event) => {
          onChange(event.target.value);
        }}
      />
    </div>
  );
}

/** Whether a name has the text that the user searches, whatever its case. */
export function matches(name: string, search: string) {
  return name.toLowerCase().includes(search.trim().toLowerCase());
}
