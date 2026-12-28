import { HttpResponse } from "msw";

/** The answer of the API that refuses a call, with its code. For a handler of a test. */
export function refuse(status: number, code: string, details?: Record<string, unknown>) {
  return HttpResponse.json({ title: "", status, detail: "", code, details }, { status });
}
