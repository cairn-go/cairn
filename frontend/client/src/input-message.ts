import type * as zod from "zod";

/**
 * What the user reads for a value that a generated Zod schema refuses. A form
 * gives it to its resolver: `zodResolver(schema, { error: inputMessage })`.
 */
export const inputMessage: zod.core.$ZodErrorMap = (issue) => {
  switch (issue.code) {
    case "invalid_type":
      return issue.input === undefined ? "This field is required." : invalid;
    case "too_small":
      if (issue.origin !== "string") {
        return invalid;
      }
      return issue.minimum === 1
        ? "This field is required."
        : `At least ${String(issue.minimum)} characters.`;
    case "too_big":
      return issue.origin === "string" ? `At most ${String(issue.maximum)} characters.` : invalid;
    case "invalid_format":
      // A form gives an empty text for what the user has not filled in or chosen.
      if (issue.input === "") {
        return "This field is required.";
      }
      return issue.format === "email" ? "This is not an email address." : invalid;
    default:
      return invalid;
  }
};

const invalid = "This value is not valid.";
