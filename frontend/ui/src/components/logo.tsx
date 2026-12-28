import { cn } from "cn";
import { useState } from "react";

const sizes = {
  sm: { frame: "size-5 rounded text-[10px]", image: "p-0.5" },
  md: { frame: "size-6 rounded text-xs", image: "p-0.5" },
  lg: { frame: "size-11 rounded-lg text-sm", image: "p-1" },
  xl: { frame: "size-16 rounded-lg text-lg", image: "p-1" },
};

interface LogoProps {
  /** Always written beside the logo, which is only a decoration. */
  name: string;
  /** The address of the image, if there is one. */
  src?: string | undefined;
  size?: keyof typeof sizes | undefined;
}

/** The image of what has a name, or its initials when it has none or it does not load. */
export function Logo({ name, src, size = "lg" }: LogoProps) {
  const [failed, setFailed] = useState<string>();

  if (src === undefined || src === failed) {
    return (
      <span
        aria-hidden
        className={cn(
          "flex shrink-0 items-center justify-center bg-primary/10 font-semibold text-primary",
          sizes[size].frame,
        )}
      >
        {initials(name)}
      </span>
    );
  }
  return (
    <span
      className={cn(
        "flex shrink-0 items-center justify-center overflow-hidden border border-border/40 bg-muted/40",
        sizes[size].frame,
      )}
    >
      <img
        alt=""
        src={src}
        className={cn("size-full object-contain", sizes[size].image)}
        onError={() => {
          setFailed(src);
        }}
      />
    </span>
  );
}

function initials(name: string) {
  const words = name.split(/\s+/).filter(Boolean).slice(0, 2);
  return words.map((word) => Array.from(word)[0]?.toUpperCase()).join("");
}
