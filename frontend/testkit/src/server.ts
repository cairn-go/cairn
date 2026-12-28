import { setupServer } from "msw/node";

/** The API that tests answer for. A test adds the handlers Orval generated. */
export const server = setupServer();
