// Command shop is the shop's host. "shop migrate" brings its database up to date, and
// "shop" serves. Its environment is the one of every host, which [hosting.Main] lists, and
// PAGES, the folder of the app, as Vite builds it.
package main

import (
	"github.com/cairn-go/cairn/hosting"

	"example.test/shop/host"
)

func main() { hosting.Main(host.Application()) }
