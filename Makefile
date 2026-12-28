# One command per check, the same locally and in CI.

.PHONY: check build test lint depcheck names format packages pack frontend generate clients generated trial

check: build lint depcheck names test generated frontend ## Every check

build: ## Compile everything
	go build ./...

test: ## Run the Go tests
	go test ./...

# The linter's version decides what it reports, and holds gofumpt's version.
lint: ## Check the Go code, its formatting and go.mod, with zero warnings
	@installed="$$(golangci-lint version --short)"; wanted="$$(cat .golangci-lint-version)"; \
	if [ "$$installed" != "$$wanted" ]; then \
		echo "golangci-lint $$wanted is required, found: $${installed:-none}" >&2; exit 1; \
	fi
	golangci-lint config verify
	golangci-lint run ./...
	go mod tidy -diff

depcheck: ## Check which layer, module and part imports which
	go run ./tools/depcheck -framework .

# The names to refuse are private: they come from the environment variable REFUSED_NAMES,
# one per line. Without it, the rest is checked.
names: ## Check that no file holds a private name, or the number of a private ticket
	go run ./tools/names .

packages: ## Install the front end's packages, as bun.lock gives them
	bun install --frozen-lockfile

# Where the archives go, and the version that they have.
ARCHIVES ?= dist/archives
VERSION ?= 0.0.0
pack: packages ## Pack the React packages and the front-end tools, as npm would serve them
	bun run pack --version $(VERSION) --out $(ARCHIVES)

# Before a version exists, or with PUBLISHED=1 one that the public registries have.
trial: $(if $(PUBLISHED),,pack) ## Try Cairn, packed as it will be published, in an application outside of this repository
	go run ./tools/trial -version $(VERSION) $(if $(PUBLISHED),,-archives $(ARCHIVES))

frontend: packages ## Compile, lint and test the React packages, then pack them
	@if git ls-files | grep -E '(^|/)(package-lock\.json|npm-shrinkwrap\.json|pnpm-lock\.yaml|yarn\.lock)$$'; then \
		echo "Bun is the only package manager here: remove these lock files" >&2; exit 1; \
	fi
	bun run typecheck
	bun run lint
	bun run format:check
	bun run test
	$(MAKE) --no-print-directory pack

# The modules with a React package, and the sample one, for the tests.
ui_packages = $(wildcard modules/*/ui)
sample_ui_packages = $(wildcard module/testdata/modules/*/ui)

# Where the ent schemas are. A package with a table of its own, such as session, is like
# a module; so are the samples of the tests.
ent_modules = '*' 'modules/*' '*/testdata/modules/*'

# The ent code first: the modules need it to compile. It starts a PostgreSQL container.
generate: ## Write every module's ent code, migrations and API client; NAME=add_cover names the new migrations
	go run ./tools/entgen $(if $(NAME),-name $(NAME)) $(ent_modules)
	$(MAKE) --no-print-directory clients

clients: packages ## Write each module's OpenAPI document, then its API client
	go run ./cmd/openapi $(ui_packages)
	go run ./module/testdata/openapi $(sample_ui_packages)
	bun run generate

generated_sums = find modules module -name node_modules -prune -o \
	\( -path '*/ui/openapi.json' -o -path '*/ui/src/internal/api/*' \) -type f -exec sha256sum {} + | LC_ALL=C sort -k 2

generated: ## Check that the ent code, the migrations and the API clients are up to date
	go run ./tools/entgen -check $(ent_modules) || { \
		echo "The ent code or the migrations are out of date: run make generate, and commit what it writes" >&2; exit 1; }
	@before="$$($(generated_sums))"; $(MAKE) --no-print-directory clients || exit 1; \
	if [ "$$before" != "$$($(generated_sums))" ]; then \
		echo "The API clients were out of date: commit what make generate has just written" >&2; exit 1; \
	fi

format: packages ## Format the code
	golangci-lint fmt
	bun run format
