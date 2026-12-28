import { useEffect, useEffectEvent, useState } from "react";
import { SearchInput } from "./search-input.tsx";

const pause = 300;

interface LiveSearchProps {
  /** What it searches, such as "Search books". */
  label: string;
  /** The text searched now, which the address may hold. */
  value: string;
  maxLength?: number;
  /** Receives the text, trimmed, once the user pauses. */
  onSearch: (text: string) => void;
}

/**
 * Searches while the user types, but not at each letter. It follows the value when
 * something else changes it, such as the back button.
 */
export function LiveSearch({ label, value, maxLength, onSearch }: LiveSearchProps) {
  // The user's text, spaces included, until the value changes without them.
  const [typed, setTyped] = useState<string>();
  const [sent, setSent] = useState<string>();
  const [seen, setSeen] = useState(value);
  if (value !== seen) {
    setSeen(value);
    setSent(undefined);
    if (value !== sent) {
      setTyped(undefined);
    }
  }

  const search = useEffectEvent((text: string) => {
    if (text !== value) {
      setSent(text);
      onSearch(text);
    }
  });
  useEffect(() => {
    if (typed === undefined) {
      return;
    }
    const timer = setTimeout(() => {
      search(typed.trim());
    }, pause);
    return () => {
      clearTimeout(timer);
    };
  }, [typed]);

  return (
    <SearchInput label={label} value={typed ?? value} maxLength={maxLength} onChange={setTyped} />
  );
}
