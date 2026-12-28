import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config";

export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      projects: [
        {
          extends: true,
          test: {
            name: "logic",
            environment: "node",
            include: [
              "test/contract/**/*.test.ts",
              "test/domain/**/*.test.ts",
              "test/application/**/*.test.ts",
              "test/theme/**/*.test.ts",
              "test/interface/**/*.test.ts",
            ],
            setupFiles: ["test/setup/no-network.ts"],
          },
        },
        {
          extends: true,
          test: {
            name: "dom",
            environment: "happy-dom",
            execArgv: ["--max-old-space-size=8192"],
            include: ["test/interface/**/*.test.tsx"],
            setupFiles: ["test/setup/no-network.ts", "test/setup/dom.ts"],
          },
        },
      ],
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
