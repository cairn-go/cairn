# Porting sheet: Volo.Abp.Validation → `cairn/validation`

- **Original**: `framework/src/Volo.Abp.Validation`, `framework/src/Volo.Abp.Validation.Abstractions`, `framework/test/Volo.Abp.Validation.Tests`, and, from `Volo.Abp.Core`, `Check` and the dynamic attributes: `framework/src/Volo.Abp.Core/Volo/Abp/Check.cs`, `framework/src/Volo.Abp.Core/Volo/Abp/Validation`, `framework/test/Volo.Abp.Core.Tests/Volo/Abp/Check_Tests.cs`, in `abpframework/abp`, tag 11.0.1
- **Serves**: the plain checks of aggregates: names, emails, and ids given by the caller. A format of its own, such as a short code that people type, has a parser in its module

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `Check.NotNullOrWhiteSpace(value, name, maxLength)` | Adapted | `Required(value, field, maxLength)` returns the value trimmed, or an error. Patterns: `BusinessException` (errors are returned); asked for: "required and trimmed strings" |
| `Check.Length(value, name, maxLength)`, null accepted | Adapted | `Optional(value, field, maxLength)`: the same as `Required`, with an empty value accepted. `Required` uses it; no aggregate calls it by itself today. Asked for: "lengths" |
| `minLength` of the string checks | Dropped | No aggregate has a minimum other than not being empty; a fixed length belongs to the parser of its format |
| `Check.NotNull` (object, string), `Check.NotNullOrEmpty` (string, collection) | Dropped | Go strings and structs are never nil; a string of white space is never wanted; no aggregate requires a non-empty list |
| `Check.NotDefaultOrNull<T>` | Adapted | `ID(id, field)`, for `uuid.UUID` alone. Asked for: "non-empty ids" |
| `Check.Positive`, `Check.Range` | Dropped | No aggregate holds a number to check; the paging input is checked by huma tags |
| `Check.AssignableTo` | Dropped | Patterns: DI container; it serves registration by type |
| `ValidationHelper.IsValidEmailAddress` | Adapted | `Email(value, field, maxLength)`: required, trimmed, then ABP's pattern. Asked for: "formats" |
| `ValidationHelper.EmailRegEx`, replaceable | Dropped | abp-core, *Never use*: package-level mutable state |
| `[RegularExpression]`, checked on an object's property | Adapted | `Format(value, field, pattern)` for the domain. `Email` uses it; no aggregate calls it by itself today. Asked for: "formats" |
| `[DynamicStringLength]`, `[DynamicMaxLength]`, `[DynamicRange]`: a DTO's limits read from static properties at run time | Dropped | abp-application-layer, *Validation*: huma tags hold a DTO's limits, written as literals, and the aggregate checks its own against the constants of `shared`, so a tag left behind weakens no rule |
| `AbpValidationException`, `ArgumentException` thrown by `Check` | Adapted | An `*apperror.Error` of kind `Validation`. The code is the reason (`Validation:Required`, `Validation:TooLong`, `Validation:InvalidFormat`), the detail `field` is the field. Asked for: "a validation error carrying the field and the reason" |
| `ValidationErrors` (a list), `IHasValidationErrors`, `WithValidationError` | Dropped | A check stops at the first failure, as `Check` does; listing every error of an input is huma's work, on the DTO |
| `LogLevel`, `IExceptionWithSelfLogging` | Dropped | Whoever handles the error logs it, as for every application error |
| `ValidationInterceptor`, its registrar, `IMethodInvocationValidator`, `IValidationEnabled`, `[EnableValidation]`, `[DisableValidation]` | Dropped | Patterns: interceptors; huma validates the input of a route |
| `IObjectValidator`, `IObjectValidationContributor`, the data annotations contributor (recursive and asynchronous), `IAttributeValidationResultProvider`, `IAbpValidationResult`, `AbpValidationOptions` | Dropped | abp-application-layer, *Validation*: huma tags, and a huma resolver across fields |
| `StringValues` (value types and their validators) | Dropped | They describe the values of features and settings, which are out of scope |
| `AbpValidationResource` and its texts | Dropped | abp-core, *Dropped*: the front end translates error codes |
| `AbpValidationModule`, `AbpValidationAbstractionsModule` | Dropped | Patterns: DI container; the package has nothing to configure |

## Behaviour to reproduce

- An empty value, or one of white space only, is refused where one is required (`Check_Tests.cs`, `NotNullOrWhiteSpace_Test`; `Check.cs`).
- A value of exactly the maximum length is accepted (`Check_Tests.cs`, `Length_Test`).
- The text checks that trim return the value, so that a check and an assignment make one line (`Check.cs`).
- Emails: the valid and invalid addresses of `Should_Validate_Emails` (`ApplicationService_Validation_Tests.cs`), `admin@localhost` included.

## Differences a user of ABP would not expect

- A failed `Check` is an `ArgumentException`, so a 500 in ABP; here it is a validation error, a 422.
- White space around a value is removed before its length is checked, and the caller must keep the returned value. ABP never trims.
- Lengths count characters (Unicode code points), as huma's `maxLength` and PostgreSQL's `varchar` do; .NET counts UTF-16 units.
- `maxLength` is not optional: every stored text has a limit.
- `Format` and `ID` return only an error, since they never change the value.
- `Format` accepts a match on part of the value unless the pattern is anchored, and an empty value only if the pattern does. .NET's `[RegularExpression]` wants the whole value to match and accepts an empty one.
- `Email` accepts what huma's `format:"email"` refuses, such as two dots in a row before the `@`, and refuses what huma accepts, such as an accented letter there. Input that comes through a route passes both.
