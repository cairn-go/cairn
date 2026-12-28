-- Create "loans_loans" table
CREATE TABLE "loans_loans" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "created_by" uuid NULL, "updated_at" timestamptz NULL, "updated_by" uuid NULL, "book_id" uuid NOT NULL, "borrower" character varying NOT NULL, PRIMARY KEY ("id"));
-- Create index "loans_loans_book_id" to table: "loans_loans"
CREATE UNIQUE INDEX "loans_loans_book_id" ON "loans_loans" ("book_id");
