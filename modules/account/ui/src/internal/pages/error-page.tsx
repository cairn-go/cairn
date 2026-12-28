import { errorMessage } from "@cairn-go/client";
import { Alert, AlertDescription, Button } from "@cairn-go/ui";
import { errorMessages } from "../errors.ts";

/**
 * Says why signing in or out failed. Its links leave the app, which only knows the
 * user from its start.
 */
export function ErrorPage({ code }: { code: string }) {
  // The address may come from anyone: an unknown code is not shown.
  const known = Object.hasOwn(errorMessages, code) ? errorMessages[code] : undefined;
  return (
    <div className="mx-auto max-w-md space-y-4">
      <Alert variant="destructive">
        <AlertDescription>{known ?? errorMessage(undefined)}</AlertDescription>
      </Alert>
      <Button asChild>
        {code === "Account:SignOutFailed" ? (
          <a href="/">Back</a>
        ) : (
          // Without the choice, the identity provider would sign the same account in.
          <a href="/auth/login?selectAccount=true">Sign in</a>
        )}
      </Button>
    </div>
  );
}
