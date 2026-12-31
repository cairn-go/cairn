---
name: abp-application-layer
description: Cairn application services, DTOs, validation tags, conversions and error handling. Use when writing or reviewing a module's contracts, internal/application or internal/httpapi.
---

> Adapted from `.agents/skills/abp-application-layer/SKILL.md` in `abpframework/abp`, tag 11.0.1 (commit e273527b5f99).
> ABP docs: https://abp.io/docs/latest/framework/architecture/domain-driven-design/application-services
> For a package's exact names and signatures, read its code: abp-core says where it is.

# Application layer

## Contracts

~~~go
package contracts

type BookAppService interface {
	Get(ctx context.Context, id uuid.UUID) (BookDto, error)
	GetList(ctx context.Context, input GetBookListInput) (ddd.PagedResultDto[BookDto], error)
	Create(ctx context.Context, input CreateBookDto) (BookDto, error)
	Update(ctx context.Context, id uuid.UUID, input UpdateBookDto) (BookDto, error)
	Delete(ctx context.Context, id uuid.UUID) error
}

type CreateBookDto struct {
	Name string `json:"name" minLength:"1" maxLength:"128" doc:"Unique name of the book"`
}
~~~

- Method names leave the entity out: `Get`, not `GetBook`. No `I` prefix, no `Async` suffix.
- The id is a parameter, never a field of an update DTO.
- DTOs in and out, never an aggregate or an ent type. No sensitive field in a DTO.
- An operation only for other modules is in a separate interface here, `{Entity}IntegrationService`, as ABP's integration services: no route, no access check, since the caller has checked its own, and both facts in its comment. The host passes the implementation. Example: `UserIntegrationService` of `cairn/modules/identity`.
- One that answers other modules **for the current user** has no route either, but does check the user, and is named after what it answers, such as a `LibraryMembershipChecker` for modules whose data belong to a library. Its callers get the refusal as it is.

| Purpose | Name |
|---|---|
| Query input | `Get{Entity}Input` |
| List input | `Get{Entity}ListInput` |
| Create, update input | `Create{Entity}Dto`, `Update{Entity}Dto` |
| Output | `{Entity}Dto` |
| List item, when it differs | `{Entity}ListItemDto` |

A paged list input embeds `ddd.PagedAndSortedResultRequestDto`, which brings the defaults and limits of ABP. Embedded inputs have exported names: huma silently ignores the others. Lists are returned with `ddd.NewListResultDto` or `ddd.NewPagedResultDto`, so that an empty one is `[]` in JSON, not `null`.

Initialisms keep Go's casing inside names (`AuthorID`, `LogoURL`); the `Dto` suffix stays as ABP writes it. JSON names are camelCase.

## Application service

A use case orchestrates: check access, open the unit of work, load, call the domain, save, convert.

~~~go
package application

func (s *BookAppService) Update(ctx context.Context, id uuid.UUID, input contracts.UpdateBookDto) (contracts.BookDto, error) {
	user, err := security.RequireUser(ctx)
	if err != nil {
		return contracts.BookDto{}, err
	}
	if err := authorization.Require(ctx, s.checker, contracts.PermissionBooksUpdate); err != nil {
		return contracts.BookDto{}, err
	}
	var book *domain.Book
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		var err error
		if book, err = s.books.Get(ctx, id); err != nil {
			return err
		}
		if err := book.Rename(input.Name); err != nil {
			return err
		}
		book.MarkUpdated(s.now(), user.ID)
		return s.books.Update(ctx, book)
	})
	if err != nil {
		return contracts.BookDto{}, err
	}
	return toBookDto(book), nil
}
~~~

- Every method starts with its access check: a permission, a membership or an ownership (abp-authorization). Integration services have none. What another module checks for the current user, as a `LibraryMembershipChecker` does, does not replace the method's own `security.RequireUser`.
- `s.uow` is the `*uow.Runner` given to the constructor. Inside `Do`, use the `ctx` it gives: the outer one is outside the transaction.
- A nested `Do`, such as another module's, joins the running one. If it fails, nothing is committed, even when its error is ignored: do not use a failed `Do` as an answer.
- What must stay after a refusal, such as counting the attempts of a user, is committed in a `Do` of its own, ended before the rest starts.
- Save explicitly with the repository: nothing tracks changes.
- Before saving, record who did it and when, which ABP does on save: `MarkCreated`, `MarkUpdated` or `MarkDeleted` of the aggregate's `ddd.Audit`. A change to a child is an update of its root.
- Send emails and delete blobs with `uow.OnCompleted(ctx, ...)`, after the commit (abp-infrastructure).
- Call the domain or a repository, not another application service of the same module.
- Uploads arrive as `[]byte`, never as a stream or an HTTP type. Their route sets `MaxBodyBytes`: huma has no default for multipart, and the host does not start without it. The kind of a file comes from its content, never from what the sender says. A file that a user gave is served with `web.NewFileOutput`, which gives it its checked `Content-Type`, `nosniff` and a `Content-Security-Policy` that runs nothing: write none of these headers yourself.
- Conversions are unexported functions of this package (`toBookDto`).

## Validation

- **Input format** (required, length, range, format): huma tags on the DTO, so that they appear in the OpenAPI document.
- **A check across fields** (ABP's `IValidatableObject`): a huma resolver on the route's input struct in `internal/httpapi`, since `contracts` cannot import huma.
- **A business rule**: the aggregate or a domain service. The aggregate also checks its own limits: a tag never replaces an invariant.

## Routes

A handler in `internal/httpapi` decodes, calls one `contracts` method and returns its DTO or its error. `cairn/web` turns application errors into RFC 9457 documents: a handler picks no error status.

~~~go
func Routes(books contracts.BookAppService) func(huma.API) {
	return func(api huma.API) {
		huma.Register(api, huma.Operation{OperationID: "get", Method: http.MethodGet, Path: "/{id}"}, …)
	}
}
~~~

- Paths and operation ids are relative to the module: in the module `books`, this is `GET /api/books/{id}`, with the id `books-get`. The empty path is the prefix itself.
- The OpenAPI schema names carry the module (`Books.BookDto`), from its folder in `modules/`, so two modules may use the same DTO name. A body is a named DTO, not an anonymous struct, whose schema would have no module.
- A `POST` that creates something has `DefaultStatus: http.StatusCreated`, whatever it returns. An output without a body answers 204.

## Errors

| ABP | Kind of application error |
|---|---|
| `AbpValidationException` | `Validation`: 422, from huma's validation as from ours (ABP: 400) |
| `AbpAuthorizationException`, anonymous caller | `Unauthenticated`: 401 |
| `AbpAuthorizationException`, signed-in user | `Forbidden`: 403 |
| `EntityNotFoundException` | `NotFound`: 404 |
| `BusinessException` | `Business`: 422 (ABP: 403) |
| `AbpDbConcurrencyException`, a race on a unique index, a deadlock | `Conflict`: 409 |
| Any other error | None: a 500 without its details |

The status of each kind belongs to `apperror.HTTPStatus`; no other code relies on it. The RFC 9457 document (`web.ProblemError`) has `title`, `status`, `detail` (the message), `code` and `details`. An input that huma refuses has the code `Web:InvalidInput` and the list `errors`, each with a `location` and a `message`. It never echoes a refused value: a resolver's message is cut at its first ": ". `cairn/web` logs each error once; no other layer does, except the handlers that a module serves outside of the API (`Handlers`, abp-module), whose errors never reach `cairn/web`.

## Anti-patterns

- The entity's name in a method, an id in an update DTO.
- An application service calling another one of its module.
- A business rule in an application service or a handler.
- An aggregate returned to the caller.

## Dropped

| ABP rule | Why |
|---|---|
| `ApplicationService` base class and its properties | Patterns: base class inheritance |
| Auto API controllers, `[RemoteService]` | Patterns: auto API controllers |
| Mapperly, AutoMapper | Patterns: object mapping |
| FluentValidation | huma tags and resolvers cover input, aggregates cover rules |
| `UserFriendlyException` and localized messages | The front end translates error codes |
