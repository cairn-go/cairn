package ddd_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/google/go-cmp/cmp"

	"github.com/cairn-go/cairn/ddd"
)

type bookDto struct {
	Name string `json:"name"`
}

func TestResultsAreWrittenInABPsShape(t *testing.T) {
	emma := []bookDto{{Name: "Emma"}}
	tests := map[string]struct {
		result any
		want   string
	}{
		"list":            {ddd.NewListResultDto(emma), `{"items":[{"name":"Emma"}]}`},
		"list of nothing": {ddd.NewListResultDto[bookDto](nil), `{"items":[]}`},
		"page":            {ddd.NewPagedResultDto(12, emma), `{"totalCount":12,"items":[{"name":"Emma"}]}`},
		"page of nothing": {ddd.NewPagedResultDto[bookDto](0, nil), `{"totalCount":0,"items":[]}`},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := json.Marshal(test.result)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != test.want {
				t.Errorf("JSON = %s, want %s", got, test.want)
			}
		})
	}
}

// GetBookListInput is a list input as a module writes it, with a filter. huma
// ignores what is embedded under an unexported name.
type GetBookListInput struct {
	ddd.PagedAndSortedResultRequestDto

	AuthorName string `query:"authorName"`
}

// bookList serves a list the way a module does. It gives back the input it
// received through received.
func bookList(received *GetBookListInput) (http.Handler, *huma.OpenAPI) {
	type input struct {
		GetBookListInput
	}
	type output struct {
		Body ddd.PagedResultDto[bookDto]
	}
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Books", "1"))
	huma.Get(api, "/books", func(_ context.Context, in *input) (*output, error) {
		*received = in.GetBookListInput
		return &output{Body: ddd.NewPagedResultDto[bookDto](0, nil)}, nil
	})
	return mux, api.OpenAPI()
}

func TestPagingAndSortingAreReadFromTheQuery(t *testing.T) {
	page := func(authorName string, skip, most int, sorting string) GetBookListInput {
		return GetBookListInput{
			PagedAndSortedResultRequestDto: ddd.PagedAndSortedResultRequestDto{SkipCount: skip, MaxResultCount: most, Sorting: sorting},
			AuthorName:                     authorName,
		}
	}
	tests := map[string]struct {
		query string
		want  GetBookListInput
	}{
		"defaults": {
			"", page("", 0, 10, ""),
		},
		"everything given": {
			"?authorName=Austen&skipCount=20&maxResultCount=5&sorting=name%20DESC,createdAt",
			page("Austen", 20, 5, "name DESC,createdAt"),
		},
		"smallest page": {
			"?maxResultCount=1", page("", 0, 1, ""),
		},
		"largest page": {
			"?maxResultCount=1000", page("", 0, 1000, ""),
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var received GetBookListInput
			handler, _ := bookList(&received)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/books"+test.query, http.NoBody))

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", response.Code, response.Body)
			}
			if diff := cmp.Diff(test.want, received); diff != "" {
				t.Errorf("input (-want +got):\n%s", diff)
			}
		})
	}
}

func TestPagingOutsideItsLimitsIsRefused(t *testing.T) {
	for _, query := range []string{"skipCount=-1", "maxResultCount=0", "maxResultCount=1001"} {
		t.Run(query, func(t *testing.T) {
			var received GetBookListInput
			handler, _ := bookList(&received)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/books?"+query, http.NoBody))

			if response.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422, body %s", response.Code, response.Body)
			}
		})
	}
}

func TestResultFieldsAreNeverNullInTheOpenAPIDocument(t *testing.T) {
	_, document := bookList(new(GetBookListInput))
	page := document.Components.Schemas.Map()["PagedResultDtoBookDto"]
	if page == nil {
		t.Fatal("the document has no schema for a page of books")
	}
	if diff := cmp.Diff([]string{"totalCount", "items"}, page.Required); diff != "" {
		t.Errorf("required fields (-want +got):\n%s", diff)
	}
	if page.Properties["items"].Nullable {
		t.Error("items may be null, want always a list")
	}
}
