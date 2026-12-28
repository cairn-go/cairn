-- Create "permission_management_grants" table
CREATE TABLE "permission_management_grants" ("id" uuid NOT NULL, "provider_name" character varying NOT NULL, "provider_key" uuid NOT NULL, "name" character varying NOT NULL, PRIMARY KEY ("id"));
-- Create index "permission_management_grants_provider_name_provider_key_name" to table: "permission_management_grants"
CREATE UNIQUE INDEX "permission_management_grants_provider_name_provider_key_name" ON "permission_management_grants" ("provider_name", "provider_key", "name");
