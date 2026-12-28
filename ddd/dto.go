package ddd

// ListResultDto is a whole list. Build it with NewListResultDto.
type ListResultDto[T any] struct {
	Items []T `json:"items" nullable:"false"`
}

// NewListResultDto returns a list result, whose items are never null in JSON.
func NewListResultDto[T any](items []T) ListResultDto[T] {
	return ListResultDto[T]{Items: orEmpty(items)}
}

// PagedResultDto is one page of a list. Build it with NewPagedResultDto.
type PagedResultDto[T any] struct {
	// TotalCount is the number of items in all the pages together.
	TotalCount int64 `json:"totalCount"`
	Items      []T   `json:"items" nullable:"false"`
}

// NewPagedResultDto returns a page, whose items are never null in JSON.
func NewPagedResultDto[T any](totalCount int64, items []T) PagedResultDto[T] {
	return PagedResultDto[T]{TotalCount: totalCount, Items: orEmpty(items)}
}

// PagedAndSortedResultRequestDto asks for one page of a sorted list. The list
// input of a module embeds it next to its filters.
//
// huma applies the default and the limits to HTTP requests only: Go code that
// builds the input itself sets MaxResultCount.
type PagedAndSortedResultRequestDto struct {
	SkipCount      int `query:"skipCount" default:"0" minimum:"0" doc:"Number of items to skip"`
	MaxResultCount int `query:"maxResultCount" default:"10" minimum:"1" maximum:"1000" doc:"Most items to return"`
	// Sorting lists field names separated by commas, each with an optional
	// direction: "name", "name DESC", "name ASC, createdAt DESC". Empty, the
	// list keeps its own order.
	Sorting string `query:"sorting" doc:"Fields to sort by, separated by commas, each optionally followed by ASC or DESC" example:"name DESC"`
}

func orEmpty[T any](items []T) []T {
	if items == nil {
		return []T{}
	}
	return items
}
