import { useId, type ReactNode } from "react";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "./card.tsx";

interface SettingsCardProps {
  title: string;
  /** What it is for, or the present value. */
  description: ReactNode;
  /** Whether what it does cannot be undone. */
  danger?: boolean;
  /** What changes the setting. */
  children: ReactNode;
}

/** One setting of a page of settings, under the title of the page. */
export function SettingsCard({ title, description, danger = false, children }: SettingsCardProps) {
  const id = useId();
  return (
    <Card
      role="region"
      aria-labelledby={id}
      className={danger ? "border-destructive/50" : undefined}
    >
      <CardHeader>
        <CardTitle id={id} role="heading" aria-level={2}>
          {title}
        </CardTitle>
        <CardDescription className="wrap-anywhere">{description}</CardDescription>
      </CardHeader>
      <CardContent>{children}</CardContent>
    </Card>
  );
}
