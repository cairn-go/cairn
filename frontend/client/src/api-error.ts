/** The RFC 9457 document of `cairn/web`, which answers every error of the API. */
export interface Problem {
  title: string;
  status: number;
  /** For developers: the user reads the translation of the code. */
  detail: string;
  code: string;
  details?: Record<string, unknown> | undefined;
  errors?: InputError[] | null | undefined;
}

/** One reason why an input is refused, for developers. */
export interface InputError {
  /** Such as `body.title`. */
  location?: string;
  message: string;
}

/** An error answered by the API, told apart by its code. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details: Record<string, unknown>;
  /** What is wrong in the input, with the code `Web:InvalidInput`. */
  readonly errors: readonly InputError[];

  constructor(problem: Problem) {
    super(`${problem.code}: ${problem.detail}`);
    this.name = "ApiError";
    this.status = problem.status;
    this.code = problem.code;
    this.details = problem.details ?? {};
    this.errors = problem.errors ?? [];
  }
}

/** Reads the error of an answer, also when something else than the host gave it. */
export async function readError(response: Response): Promise<ApiError> {
  if (response.headers.get("Content-Type")?.includes("json")) {
    const body = (await response.json().catch(() => null)) as Partial<Problem> | null;
    if (typeof body?.code === "string") {
      return new ApiError({
        title: "",
        detail: "",
        ...body,
        code: body.code,
        status: response.status,
      });
    }
  }
  return new ApiError({
    title: response.statusText,
    status: response.status,
    detail: "The answer is not a problem document.",
    code: "Web:UnexpectedAnswer",
  });
}
