-- Create "identity_roles" table
CREATE TABLE "identity_roles" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "created_by" uuid NULL, "updated_at" timestamptz NULL, "updated_by" uuid NULL, "name" character varying NOT NULL, "normalized_name" character varying NOT NULL, "is_static" boolean NOT NULL, PRIMARY KEY ("id"));
-- Create index "identity_roles_normalized_name" to table: "identity_roles"
CREATE UNIQUE INDEX "identity_roles_normalized_name" ON "identity_roles" ("normalized_name");
-- Create "identity_users" table
CREATE TABLE "identity_users" ("id" uuid NOT NULL, "created_at" timestamptz NOT NULL, "created_by" uuid NULL, "updated_at" timestamptz NULL, "updated_by" uuid NULL, "subject" character varying NOT NULL, "name" character varying NOT NULL, "email" character varying NOT NULL, PRIMARY KEY ("id"));
-- Create index "identity_users_subject" to table: "identity_users"
CREATE UNIQUE INDEX "identity_users_subject" ON "identity_users" ("subject");
-- Create "identity_user_roles" table
CREATE TABLE "identity_user_roles" ("id" uuid NOT NULL, "role_id" uuid NOT NULL, "user_id" uuid NOT NULL, PRIMARY KEY ("id"), CONSTRAINT "identity_user_roles_identity_users_roles" FOREIGN KEY ("user_id") REFERENCES "identity_users" ("id") ON UPDATE NO ACTION ON DELETE CASCADE);
-- Create index "identity_user_roles_role_id" to table: "identity_user_roles"
CREATE INDEX "identity_user_roles_role_id" ON "identity_user_roles" ("role_id");
-- Create index "identity_user_roles_user_id_role_id" to table: "identity_user_roles"
CREATE UNIQUE INDEX "identity_user_roles_user_id_role_id" ON "identity_user_roles" ("user_id", "role_id");
