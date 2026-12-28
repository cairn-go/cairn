import { Button } from "@cairn-go/ui";
import { ShieldCheck } from "lucide-react";
import type { MouseEventHandler } from "react";

interface PermissionsButtonProps {
  /** Of the role or of the user. */
  name: string;
  onClick: MouseEventHandler<HTMLButtonElement>;
}

/** Opens the permissions of a role or of a user, in their row. */
export function PermissionsButton({ name, onClick }: PermissionsButtonProps) {
  return (
    <Button
      variant="outline"
      size="sm"
      aria-haspopup="dialog"
      aria-label={`Permissions of ${name}`}
      onClick={onClick}
    >
      <ShieldCheck />
      Permissions
    </Button>
  );
}
