# Porting sheet: Volo.Abp.AspNetCore.Mvc → `cairn/web`

- **Original**: `framework/src/Volo.Abp.AspNetCore.Mvc`, with what it needs to answer an error or show its API: `Volo.Abp.AspNetCore/Volo/Abp/AspNetCore/ExceptionHandling`, `Volo.Abp.ExceptionHandling` (the error body) `Volo.Abp.Http/Volo/Abp/Http/AbpHttpConsts.cs` and `Volo.Abp.Swashbuckle`, in `abpframework/abp`, tag 11.0.1
- **Serves**: the HTTP API of every module, the RFC 9457 errors that the front end reads, and the OpenAPI document that each module's client is generated from

| ABP feature | Decision | In Cairn, or why not |
|---|---|---|
| `AbpAspNetCoreMvcModule`: setting MVC up, controllers of every module added to the application | Adapted | `RegisterModules(mux, config, app)` registers the routes of the composed modules with huma on a `ServeMux`. Asked for: "sets huma up on the standard `ServeMux`" |
| Conventional controllers, their options and route builder (`Conventions/`), `AbpHttpMethod` conventions, `ActionDescriptorExtensions`, `ApplicationPartSorter`, `ReplaceControllersAttribute`, `AbpAspNetCoreMvcConventionalRegistrar` | Dropped | Patterns: auto API controllers |
| URL `/api/<root path>/…` (`ConventionalRouteBuilder`) | Adapted | `/api/<module>/…`, the module's name being its prefix. Asked for: "groups each module's routes under its prefix" |
| `AbpExceptionFilter`, `AbpExceptionHandlingMiddleware`: one place turns an exception into a status and a body | Adapted | huma's error constructor, replaced once for the process: any error that a handler, a resolver or a middleware gives to huma becomes a `ProblemError`. `WriteError` does the same for a middleware around the host, such as `security.Middleware`. Asked for: "turns application errors into RFC 9457 documents" |
| `RemoteServiceErrorResponse`, `RemoteServiceErrorInfo` (`code`, `message`, `data`) | Adapted | `ProblemError`: the RFC 9457 members, `code` and `details`. Asked for: same line |
| `RemoteServiceValidationErrorInfo` (`message`, `members`) | Adapted | `errors`: a message and the location of the input, never the refused value. abp-application-layer: Errors |
| Logging the exception once, by its level | Adapted | `log/slog`: an unexpected error as an error, an application error as information, with the route, when one was reached, and not the URL. The logger is `slog`'s default one, since huma's error constructor serves the whole process. Asked for: application errors "mapped to HTTP statuses" |
| `_AbpErrorFormat` response header | Dropped | `application/problem+json` says it |
| Error handling only for actions returning an object, pages and redirects otherwise; `IAbpAuthorizationExceptionHandler` | Dropped | This package serves no page: a refused caller gets 401 or 403 |
| `IExceptionNotifier`; no-cache headers on an error | Dropped | Nothing subscribes to errors; no response is cacheable here |
| `AbpValidationActionFilter`, `IModelStateValidator`, `DataAnnotations/`, `AbpValidationHtmlAttributeProvider` | Adapted | huma validates the input against the DTO's tags. abp-application-layer: Validation |
| `AbpNoContentActionFilter`, `AbpNoContentApiDescriptionProvider`: 204 when nothing is returned | Kept | huma does it for an output without a body |
| `AbpRemoteServiceApiDescriptionProvider`: the error body documented on every operation | Kept | The `ProblemError` schema, as each operation's default response |
| `Volo.Abp.Swashbuckle`: OpenAPI document and its page, only the application's own paths, enum names | Adapted | huma's OpenAPI 3.1 document and page, under `/api`. Asked for: "serves the OpenAPI 3.1 document with its documentation page" |
| Schema ids and operations grouped by controller (Swashbuckle's settings in ABP's templates) | Adapted | Schema names, operation ids and tags carry the module, so modules cannot collide. abp-application-layer: Routes |
| `AbpApiDefinitionController`, `AspNetCoreApiDescriptionModelProvider`, `ProxyScripting/`, `XmlDocumentationProvider`: one module's API described for client generation | Adapted | `ModuleDocument(config, descriptor)`: the OpenAPI document of one module's routes. Asked for: "for that module's generated client" |
| `ContentFormatters/` (`IRemoteStreamContent`), `AbpFormFileExtensions` | Adapted | huma's own bodies; registration refuses an upload without a body limit. `NewFileOutput` serves a file that a user gave, with the headers that keep it from running in the site and that say who may keep it; `FileResponses` documents it. abp-application-layer: Application service |
| `Uow/` (`AbpUowActionFilter`) | Dropped | Patterns: interceptors; application services call `uow.Do` |
| `AntiForgery/` | Dropped | No token, and no protection in this package either: `cairn/hosting` puts the standard library's `http.NewCrossOriginProtection` around the whole handler of a host, with its public address as a trusted origin. A host written without it must do the same. The session is a cookie, and `SameSite=Lax` alone does not stop a page of another subdomain of the same site from acting for a signed-in user. |
| `ApplicationConfigurations/` | Dropped | The current user and their permissions are account's |
| `ChallengeAccountController` | Dropped | Sign-in is account's, outside `/api` |
| `Auditing/`, `Features/`, `GlobalFeatures/`, `Localization/`, `ObjectExtending/`, `MultiTenancy/`, API versioning, telemetry, `SwaggerOidcFlows` | Dropped | Out of scope: no module needs them |
| `AbpController`, `AbpControllerBase`, `ActionResultHelper`, `AbpActionContextExtensions` | Dropped | Patterns: base class inheritance |
| `AbpViewComponent`, `ViewFeatures/`, page filters, `Libs/`, `Json/`, `Infrastructure/`, `ModelBinding/`, `AbpInterceptedAsyncEnumerableActionFilter` | Dropped | Workings of MVC and Razor; huma and `encoding/json` read and write the bodies |

## Behaviour to reproduce

- Status and body follow the error (`ExceptionHandling/ExceptionTestController_Tests.cs`); the statuses are those of `apperror.HTTPStatus`.
- An unknown error answers 500 with a general message, and its text only goes to the log (`DefaultExceptionToErrorInfoConverter.cs`).
- Every error is logged once, where it is answered (`AbpExceptionFilter.cs`).
- An operation returning nothing answers 204 (`Response/AbpNoContentActionFilter.cs`).

## Differences a user of ABP would not expect

- ABP checks an anti-forgery token by default. Here a host written without `cairn/hosting` that adds no cross-origin protection has none, and nothing says so.
- Every refused input answers 422, a missing or malformed body included, with the code `Web:InvalidInput`. ABP answers 400.
- `code` is always there. Errors that come from HTTP itself have the one of their status: `Web:RequestEntityTooLarge`, `Web:InternalServerError`.
- An error that a handler makes with huma's own helpers (`huma.Error404NotFound`) is answered but not logged: handlers return application errors, and pick no status.
- A path or method that no route has gets `ServeMux`'s plain text 404 or 405, not a problem document.
- A panic is not turned into a response: `net/http` logs it and closes the connection.
- An unknown property in a body is refused, where ABP ignores it.
- Two modules' folders with the same name and a DTO of the same name stop the host at start-up. So does an upload without a limit: both are programming mistakes.
