# Cairn keeps ABP's architecture, in standard Go

Cairn keeps ABP's software architecture (modules, layered DDD, the same separations and dependency rules) and rebuilds only the features that the applications built on it need. A literal port would bring .NET designs, such as dynamic proxies, interceptors, ambient state and inheritance, into a language that has none of them; and much of ABP's behaviour comes from ASP.NET Core, EF Core and OpenIddict underneath.

## Considered options

- **Porting ABP one to one**: about 166,000 lines of C# with the packages it depends on, for a result that is not Go.
- **Goravel**, a full framework for Go: rejected in favour of standard Go.

## Consequences

An ABP pattern that is not idiomatic Go is replaced: a host calls constructors in order instead of a DI container, checks and transactions are explicit calls instead of interceptors. The `PORTING.md` of each package says what is kept, adapted or dropped, and why.
