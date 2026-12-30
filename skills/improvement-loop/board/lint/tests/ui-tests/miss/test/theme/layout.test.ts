import { it } from "vitest";
import { readFileSync } from "node:fs";
it("x", () => readFileSync(new URL("../../src/interface/theme/drawer.css", import.meta.url)));
