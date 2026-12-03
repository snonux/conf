// Schema-only database init for the self-built keybr image.
//
// Upstream's packages/devenv/lib/initdb.ts calls createSchema(knex) and then
// inserts a demo login (user@localhost, token "xyz", reachable at
// /login/xyz). Skipping initdb.ts entirely also skipped the schema, so every
// DB-backed endpoint (/_/high-scores, ...) failed with "no such table: user".
// This keeps only the createSchema part. createSchema creates each table only
// when it is missing (schema.hasTable), so running it on every container
// start is idempotent and never touches existing rows.
//
// The Dockerfile copies this file to packages/devenv/lib/ (whose package
// already depends on @keybr/config, @keybr/database and @keybr/logger) and
// adds it as a webpack entry, so it lands in root/lib/initschema.js next to
// the server bundle and runs with plain node, without node_modules.

import { Container } from "@fastr/invert";
import { ConfigModule, Env } from "@keybr/config";
import { createSchema } from "@keybr/database";
import { Logger } from "@keybr/logger";
import Knex from "knex";

Env.probeFilesSync();
const container = new Container();
container.load(new ConfigModule());
const knex = container.get(Knex);

async function exec() {
  try {
    await createSchema(knex);
    Logger.info(`Database schema is in place.`);
  } finally {
    await knex.destroy();
  }
}

// Unlike initdb.ts, fail the container start on an error instead of only
// logging it: a server without its schema 500s on every DB endpoint.
exec().catch((err) => {
  console.error(err);
  process.exit(1);
});
