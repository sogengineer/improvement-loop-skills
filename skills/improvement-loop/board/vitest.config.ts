import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config";

export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      environment: "node",
      include: ["test/**/*.test.ts", "test/interface/sends.test.tsx"],
      setupFiles: ["test/setup/no-network.ts"],
      coverage: {
        provider: "v8",
        include: ["src/domain/**", "src/application/**", "src/contract/**"],
        thresholds: {
          "src/domain/**": { lines: 100, branches: 100, functions: 100, statements: 100 },
          "src/application/**": { lines: 100, branches: 100, functions: 100, statements: 100 },
          "src/contract/**": { lines: 100, branches: 100, functions: 100, statements: 100 },
        },
      },
    },
  }),
);
