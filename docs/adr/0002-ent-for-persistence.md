# ent for persistence, confined to one layer

Each module stores its data with ent, used only in its `internal/ent` layer. ent generates the migrations, builds dynamic list queries, and has a declarative schema that other tools can read.

## Considered options

- **sqlc**: has none of these three.
- **GORM**: reflection at run time, an implicit filter for soft deletion, and updates that miss zero values.
- **Jet** and **Bob**: they start from the database, with migrations written by hand.
- **Bun**: rejected, because we wanted a code-first approach.
