package entcore

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	entsql "entgo.io/ent/dialect/sql"

	"github.com/cairn-go/cairn/apperror"
)

// Sort reads the sorting of a list input, "name DESC, createdAt", or byDefault
// when it is empty, and returns what to give to the query's Order. The keys of
// columns are the fields a caller may sort by, as the API names them; any other
// text is a validation error.
//
//	order, err := entcore.Sort[role.OrderOption](sorting, "name", map[string]string{
//		"name": role.FieldName, "createdAt": role.FieldCreatedAt,
//	})
//
// Equal rows are sorted by id, that is by creation, so that pages never overlap.
func Sort[O ~func(*entsql.Selector)](sorting, byDefault string, columns map[string]string) ([]O, error) {
	if strings.TrimSpace(sorting) == "" {
		sorting = byDefault
	}
	var order []O
	for term := range strings.SplitSeq(sorting, ",") {
		words := strings.Fields(term)
		if len(words) == 0 || len(words) > 2 {
			return nil, invalidSorting(columns)
		}
		column, ok := columns[words[0]]
		if !ok {
			return nil, invalidSorting(columns)
		}
		direction := entsql.Asc
		if len(words) == 2 {
			switch strings.ToUpper(words[1]) {
			case "ASC":
			case "DESC":
				direction = entsql.Desc
			default:
				return nil, invalidSorting(columns)
			}
		}
		order = append(order, by[O](column, direction))
	}
	return append(order, by[O]("id", entsql.Asc)), nil
}

func by[O ~func(*entsql.Selector)](column string, direction func(string) string) O {
	return func(s *entsql.Selector) { s.OrderBy(direction(s.C(column))) }
}

func invalidSorting(columns map[string]string) error {
	fields := slices.Sorted(maps.Keys(columns))
	message := fmt.Sprintf("sort by %s, separated by commas, each optionally followed by ASC or DESC", strings.Join(fields, ", "))
	return apperror.New(apperror.Validation, CodeInvalidSorting, message).With("field", "sorting").With("sortableFields", fields)
}

// A pageable is the query that ent generates for an entity E.
type pageable[Q, E any] interface {
	Clone() Q
	Count(ctx context.Context) (int, error)
	Offset(offset int) Q
	Limit(limit int) Q
	All(ctx context.Context) ([]E, error)
}

// Page returns one page of a query, already filtered and sorted, and how many
// rows it has in all. A maxResultCount of 0 asks for the number only: the
// default of the list input applies to HTTP requests, not to Go code.
func Page[Q pageable[Q, E], E any](ctx context.Context, query Q, skipCount, maxResultCount int) (rows []E, total int64, err error) {
	count, err := query.Clone().Count(ctx)
	if err != nil || maxResultCount == 0 {
		return nil, int64(count), err
	}
	rows, err = query.Offset(skipCount).Limit(maxResultCount).All(ctx)
	return rows, int64(count), err
}
