package web

import (
	"fmt"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// A FileOutput is the output of a route that serves a file given by a user, such as a
// logo: see [NewFileOutput].
type FileOutput struct {
	ContentType  string `header:"Content-Type"`
	CacheControl string `header:"Cache-Control"`
	// The content comes from a user: nothing in it may run as a page of the site.
	ContentTypeOptions    string `header:"X-Content-Type-Options"`
	ContentSecurityPolicy string `header:"Content-Security-Policy"`
	Body                  []byte
}

// NewFileOutput answers with a file. The type is the one found in the content when it
// was accepted, not what its sender said.
//
// The browser of the caller may keep the file, and no cache that others share. It asks
// again each time unless versioned says that the address changes with the content, and
// that it is the address of this one.
func NewFileOutput(content []byte, contentType string, versioned bool) *FileOutput {
	cacheControl := "private, no-cache"
	if versioned {
		const year = 365 * 24 * time.Hour
		cacheControl = fmt.Sprintf("private, max-age=%d, immutable", int(year.Seconds()))
	}
	return &FileOutput{
		ContentType: contentType, CacheControl: cacheControl,
		ContentTypeOptions: "nosniff", ContentSecurityPolicy: "default-src 'none'; sandbox", Body: content,
	}
}

// FileResponses documents a route that answers a [FileOutput] of one of these types,
// for the Responses of its operation.
func FileResponses(description string, contentTypes ...string) map[string]*huma.Response {
	file := &huma.MediaType{Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}}
	content := make(map[string]*huma.MediaType, len(contentTypes))
	for _, contentType := range contentTypes {
		content[contentType] = file
	}
	return map[string]*huma.Response{"200": {Description: description, Content: content}}
}
