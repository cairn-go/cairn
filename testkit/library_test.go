package testkit_test

import (
	"context"
	"net/http"
	"slices"
	"uuid"

	"github.com/danielgtaylor/huma/v2"

	"github.com/cairn-go/cairn/authorization"
	"github.com/cairn-go/cairn/ddd"
	bookscontracts "github.com/cairn-go/cairn/entcore/testdata/modules/books/contracts"
	booksshared "github.com/cairn-go/cairn/entcore/testdata/modules/books/shared"
	"github.com/cairn-go/cairn/events"
	"github.com/cairn-go/cairn/module"
	"github.com/cairn-go/cairn/security"
)

const (
	permissionBooks = "Library.Books"
	permissionAdd   = "Library.Books.Add"
)

func permissions() []authorization.PermissionGroup {
	return []authorization.PermissionGroup{{Name: "Library", Permissions: []authorization.Permission{
		{Name: permissionBooks, Children: []authorization.Permission{{Name: permissionAdd}}},
	}}}
}

type descriptor module.Descriptor

func (d descriptor) Descriptor() module.Descriptor { return module.Descriptor(d) }

// library is a module in one piece: a signed-in user lists the books, and one
// who holds the permission adds some.
type library struct {
	books   bookscontracts.BookAppService
	checker authorization.Checker
	renamed []string
}

func (l *library) Descriptor() module.Descriptor {
	return module.Descriptor{
		Name: "library", Permissions: permissions(), Routes: l.routes,
		EventHandlers: func(bus *events.Bus) {
			events.Subscribe(bus, func(_ context.Context, event booksshared.BookRenamed) error {
				l.renamed = append(l.renamed, event.Name)
				return nil
			})
		},
	}
}

type bookDto struct {
	Name      string    `json:"name"`
	CreatedBy uuid.UUID `json:"createdBy,omitzero"`
}

type bookInput struct{ Body bookDto }

type bookOutput struct{ Body bookDto }

type booksOutput struct{ Body []bookDto }

func (l *library) routes(api huma.API) {
	huma.Register(api, huma.Operation{OperationID: "add", Method: http.MethodPost, Path: "/books", DefaultStatus: http.StatusCreated}, l.add)
	huma.Register(api, huma.Operation{OperationID: "list", Method: http.MethodGet, Path: "/books"}, l.list)
}

func (l *library) add(ctx context.Context, input *bookInput) (*bookOutput, error) {
	if err := authorization.Require(ctx, l.checker, permissionAdd); err != nil {
		return nil, err
	}
	user, err := security.RequireUser(ctx)
	if err != nil {
		return nil, err
	}
	id, err := l.books.Create(ctx, input.Body.Name, user.ID)
	if err != nil {
		return nil, err
	}
	book, err := l.books.Get(ctx, id)
	return &bookOutput{Body: bookDto{Name: book.Name, CreatedBy: book.CreatedBy}}, err
}

func (l *library) list(ctx context.Context, _ *struct{}) (*booksOutput, error) {
	if _, err := security.RequireUser(ctx); err != nil {
		return nil, err
	}
	page, err := l.books.GetList(ctx, ddd.PagedAndSortedResultRequestDto{MaxResultCount: 100})
	if err != nil {
		return nil, err
	}
	output := &booksOutput{}
	for i := range page.Items {
		output.Body = append(output.Body, bookDto{Name: page.Items[i].Name, CreatedBy: page.Items[i].CreatedBy})
	}
	return output, nil
}

// grants is a real checker, but for its grants, which permission-management
// keeps in the database.
type grants struct {
	registry *authorization.Registry
	names    map[uuid.UUID][]string
}

func (g grants) IsGranted(ctx context.Context, name string) (bool, error) {
	user, _ := security.CurrentUser(ctx)
	return g.registry.IsEffective(name, func(name string) bool { return slices.Contains(g.names[user.ID], name) }), nil
}
