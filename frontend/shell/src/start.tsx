import { loadCurrentUser, type CurrentUser } from "@cairn-go/account";
import { errorMessage } from "@cairn-go/client";
import { ErrorAlert } from "@cairn-go/ui";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createApp, type AppConfig } from "./create-app.tsx";

const elementId = "root";

/**
 * Shows the app in the element `root` of the document, once it knows the user, whose permissions
 * the pages need: without a session, the browser leaves for the sign-in instead. The pages open to
 * everyone show without a user. It returns what takes the app away, for tests.
 */
export async function start(app: AppConfig): Promise<() => void> {
  const element = document.getElementById(elementId);
  if (!element) {
    throw new Error(`the document has no element with the id "${elementId}"`);
  }
  const root = createRoot(element);
  const stop = () => {
    root.unmount();
  };

  let user: CurrentUser | undefined;
  const isPublic = app.modules.some(({ publicPaths }) =>
    publicPaths?.includes(window.location.pathname),
  );
  if (!isPublic) {
    try {
      user = await loadCurrentUser();
    } catch (error) {
      root.render(<ErrorAlert>{errorMessage(error)}</ErrorAlert>);
      return stop;
    }
    if (!user) {
      return stop; // the browser is leaving for the sign-in
    }
  }
  root.render(<StrictMode>{createApp(app, user)}</StrictMode>);
  return stop;
}
