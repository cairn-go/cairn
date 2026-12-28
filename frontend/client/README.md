# @cairn-go/client

What calls the API of a Cairn application: errors, texts for errors, and the function under every generated client.

Every client that Orval generates with `@cairn-go/clientgen` calls the API through this package.

- `createQueryClient()`: the TanStack Query client of the application.
- `ApiError`: a refused call, with its status, its code and its details.
- `errorMessage(error, messages)`: the text to show for an error, by its code.
- `inputMessage`: the texts of refused inputs, for the Zod resolver of a form.
- `apiUrl(path)` and `signInUrl(returnUrl)`: addresses to put in a page.

Part of [Cairn](https://github.com/cairn-go/cairn), a framework for applications made of modules: all its packages have one version. Under LGPL-3.0; see `LICENSE`, `COPYING` and `NOTICE`.
