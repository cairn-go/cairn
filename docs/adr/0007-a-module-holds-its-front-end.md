# A module holds its front end

A module's React package and its generated API client are in the module, next to its Go layers. ABP keeps them apart, in npm packages of their own. Together, a module is ported, changed, reviewed and reused as a whole, and a change of its API lands with that of its pages.

## Consequences

The packages of two modules never import each other: a page leads to another module's by its address, and data of another module comes through the Go side, by its contracts.
