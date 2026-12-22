#!/usr/bin/env node
import { fileURLToPath } from "node:url";
import { runTokenLint } from "@fe-platform/checks/tokens";

const root = fileURLToPath(new URL("..", import.meta.url));
process.exit(runTokenLint(root, process.argv.slice(2)));
