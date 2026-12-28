# huma for the HTTP API, with the code as the source

Routes are declared in Go with huma, which derives the OpenAPI document from them; the front end's clients are generated from that document. The code is the only source: nothing has to be kept in step by hand.

## Considered options

- **oapi-codegen**: starts from the specification, which is a YAML file per module to maintain.
- **Fuego**: still 0.x, without a release since February 2025.
- **swaggo**: reads comments, which drift from the code.
