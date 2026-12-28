# Porting sheet: Volo.Abp.ExceptionHandling → `cairn/apperror`

- **Original**: `framework/src/Volo.Abp.ExceptionHandling`, with the exceptions and the status mapping it works on: `Volo.Abp.Core` (`BusinessException.cs`, `UserFriendlyException.cs`, `ExceptionHandling/`), `Volo.Abp.AspNetCore/Volo/Abp/AspNetCore/ExceptionHandling`, `Volo.Abp.Security/Volo/Abp/Authorization/AbpAuthorizationException.cs`, `Volo.Abp.Validation.Abstractions/Volo/Abp/Validation/AbpValidationException.cs`, `Volo.Abp.Data/Volo/Abp/Data/AbpDbConcurrencyException.cs`, in `abpframework/abp`, tag 11.0.1
- **Serves**: every refusal that a caller must understand, from any layer (a taken name, an expired invitation, a missing permission), and the status that `cairn/web` answers with

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `BusinessException`, `IBusinessException` | Adapted | `*apperror.Error` of kind `Business`, a returned value. Patterns: `BusinessException` |
| `EntityNotFoundException` (entity type, id) | Adapted | Kind `NotFound`; the code names the entity, a detail may hold its id. Asked for: "an application error has a kind" |
| `AbpValidationException` | Adapted | Kind `Validation`; the reason is the code and the field a detail (`cairn/validation`). Asked for: same line |
| `AbpAuthorizationException` | Adapted | Two kinds, `Forbidden` and `Unauthenticated`: the code that refuses knows which, so the status does not depend on the request. Asked for: same line |
| `AbpDbConcurrencyException` | Adapted | Kind `Conflict`, also for a race on a unique index. Asked for: same line |
| Error code (`IHasErrorCode`), `Namespace:Code` | Adapted | Required, as `Module:Reason`: `New` panics on any other form, as `regexp.MustCompile` does, since codes are constants and a wrong one is a programming mistake. Asked for: "codes are namespaced per module" |
| Message | Adapted | `Message`: required (`New` panics without one), in English, for developers and as the fallback of a missing translation. abp-core: *Dropped*, localization |
| `WithData`, `Exception.Data` | Adapted | `With(name, value)` and `Details()`; `With` returns a copy, so an error can be shared. Asked for: "a code and details" |
| `IHasErrorDetails` (a second, longer text) | Dropped | Localized text for the user; the front end writes it from the code |
| Inner exception | Kept | `Wrap(cause)`, reached by `errors.Is` and `errors.As` |
| `TryToGetActualException`: looking inside an `AggregateException` | Adapted | `errors.As` finds the error under any wrapping and in `errors.Join`. Patterns: `BusinessException` |
| `IHttpExceptionStatusCodeFinder`, `DefaultHttpExceptionStatusCodeFinder` | Adapted | `HTTPStatus(err)`: one status per kind, 500 for any other error. Asked for: "maps to an HTTP status" |
| `AbpExceptionHttpStatusCodeOptions` (a status per code), `IHasHttpStatusCode` | Dropped | Nothing needs a status other than its kind's: choose the right kind |
| `NotImplementedException` → 501 | Dropped | Nothing here is left unimplemented |
| `UserFriendlyException`, `ILocalizeErrorMessage`, `AbpExceptionLocalizationOptions`, `AbpExceptionHandlingResource` and its texts, `AbpExceptionHandlingConsts` | Dropped | abp-core, *Dropped*: the front end translates error codes |
| `IExceptionToErrorInfoConverter`, `RemoteServiceErrorInfo`, `RemoteServiceErrorResponse`, `RemoteServiceValidationErrorInfo`, `AbpExceptionHandlingOptions` | Dropped | The response is an RFC 9457 document, which belongs to `cairn/web`; details and stack traces of unknown errors are never sent |
| `AbpValidationException.ValidationErrors` (a list) | Dropped | Several input errors at once are huma's, on the DTO; a domain check stops at the first failure, as ABP's `Check` does |
| `AbpRemoteCallException` | Dropped | No client proxies between services |
| `IExceptionNotifier`, `ExceptionSubscriber` | Dropped | Nothing subscribes to errors |
| `IHasLogLevel`, `IExceptionWithSelfLogging` | Dropped | Whoever handles the error logs it, by its status |
| `AbpExceptionFilter`, `AbpExceptionHandlingMiddleware`, `IAbpAuthorizationExceptionHandler` | Dropped | HTTP handling belongs to `cairn/web` |
| `AbpExceptionHandlingModule` | Dropped | Patterns: DI container; the package has nothing to configure |

## Behaviour to reproduce

- Status by type of error, 500 for an unknown one (`DefaultHttpExceptionStatusCodeFinder.cs`):

  | Kind | Status | ABP |
  |---|---|---|
  | `NotFound` | 404 | 404 |
  | `Validation` | 422 | 400 |
  | `Unauthenticated` | 401 | 401, anonymous caller |
  | `Forbidden` | 403 | 403, signed-in caller |
  | `Conflict` | 409 | 409 |
  | `Business` | 422 | 403 |

- Data travels with the error to the client, never that of an unknown error (`ExceptionToErrorInfoConverter_Tests.cs`): details are public, a wrapped cause is not. `Message` and `Details` never include the cause.
- Setting the same data name twice keeps the last value (`BusinessException.WithData`).

## Differences a user of ABP would not expect

- `Business` answers 422, not 403: `Forbidden` has its own kind here, and a 403 would tell the front end that access is missing when a rule refused the action. The code tells it from `Validation`.
- `Validation` answers 422, not 400, like huma's own validation.
- The details of every kind are public. ABP sends `Data` only for an `IBusinessException` unless configured (`AbpExceptionHandlingOptions.cs`), not for an authorization, validation or not found exception.
- ABP reads the status of the outermost exception only: a `BusinessException` inside an `AggregateException` answers 500, and is unwrapped only for the body. Here an application error keeps its status under any wrapping; when several are nested, the outermost wins.
- `errors.Is` between two application errors compares kind and code, not message, details or cause.
