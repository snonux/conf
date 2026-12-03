#!/usr/bin/env node

// Launcher for the schema-only init bundle (see initschema.ts), copied to
// root/initschema.js; same shape as upstream's root/keybr.js.

"use strict";

require("./_config.js");
require("./lib/initschema.js");
