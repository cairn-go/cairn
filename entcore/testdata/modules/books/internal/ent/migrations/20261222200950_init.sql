-- Create "books_books" table
CREATE TABLE "books_books" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "created_by" uuid NULL, "updated_at" timestamptz NULL, "updated_by" uuid NULL, "deleted_at" timestamptz NULL, "deleted_by" uuid NULL, "name" character varying NOT NULL, PRIMARY KEY ("id"));
-- Create index "books_books_name" to table: "books_books"
CREATE UNIQUE INDEX "books_books_name" ON "books_books" ("name") WHERE (deleted_at IS NULL);
-- Create "books_reviews" table
CREATE TABLE "books_reviews" ("id" uuid NOT NULL, "text" character varying NOT NULL, "book_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "books_reviews_books_books_reviews" FOREIGN KEY ("book_id") REFERENCES "books_books" ("id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "books_reviews_book_id" to table: "books_reviews"
CREATE INDEX "books_reviews_book_id" ON "books_reviews" ("book_id");
