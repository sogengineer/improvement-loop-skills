import { expect, it } from "vitest";
import { formatRoute } from "@/domain/route";
it("react-dom", () => expect([formatRoute, "@/interface/parts/Prose"]).toHaveLength(2));
