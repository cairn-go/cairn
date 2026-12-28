-- Create "session_sessions" table
CREATE TABLE "session_sessions" ("id" uuid NOT NULL, "token_hash" bytea NOT NULL, "user_id" uuid NOT NULL, "user_name" character varying NOT NULL, "user_email" character varying NOT NULL, "id_token" character varying NOT NULL, "expires_at" timestamptz NOT NULL, PRIMARY KEY ("id"));
-- Create index "session_sessions_expires_at" to table: "session_sessions"
CREATE INDEX "session_sessions_expires_at" ON "session_sessions" ("expires_at");
-- Create index "session_sessions_token_hash" to table: "session_sessions"
CREATE UNIQUE INDEX "session_sessions_token_hash" ON "session_sessions" ("token_hash");
-- Create index "session_sessions_user_id" to table: "session_sessions"
CREATE INDEX "session_sessions_user_id" ON "session_sessions" ("user_id");
