# Refused input answers 422

Every validation error answers 422, whether huma finds it in the request or the domain refuses a value, with a problem document (RFC 9457) that holds an error code. ABP answers 400; huma's own validation answers 422, and the domain's follows it.

A business rule that refuses an action also answers 422, where ABP answers 403: a 403 would tell the front end that access is missing.
