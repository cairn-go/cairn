import type { ReactNode } from "react";
import { Alert, AlertDescription } from "./alert.tsx";

/** Says what went wrong, such as why a call to the API failed. */
export function ErrorAlert({ children }: { children: ReactNode }) {
  return (
    <Alert variant="destructive">
      <AlertDescription>{children}</AlertDescription>
    </Alert>
  );
}
