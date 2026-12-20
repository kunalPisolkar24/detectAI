import path from "node:path"
import { fileURLToPath } from "node:url"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vitest/config"

const rootDir = path.dirname(fileURLToPath(import.meta.url))

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": rootDir,
    },
  },
  test: {
    environment: "jsdom",
    globals: false,
    setupFiles: ["./vitest.setup.ts"],
    env: {
      NEXT_PUBLIC_ENV_TYPE: "dev",
      NEXT_PUBLIC_TURNSTILE_SITE_KEY: "test-turnstile-site-key",
      NEXT_PUBLIC_PADDLE_CLIENT_TOKEN: "",
      NEXT_PUBLIC_PADDLE_MONTHLY_PRICE_ID: "",
      NEXT_PUBLIC_PADDLE_YEARLY_PRICE_ID: "",
      TURNSTILE_SECRET_KEY: "test-turnstile-secret-key",
      OTEL_EXPORTER_OTLP_ENDPOINT: "",
      NEW_RELIC_LICENSE_KEY: "",
    },
    include: ["**/__tests__/**/*.test.{ts,tsx}"],
    exclude: ["**/node_modules/**", "**/.next/**"],
    coverage: {
      provider: "v8",
      reporter: ["text", "html", "lcov", "json-summary"],
      reportsDirectory: "./coverage",
      include: [
        "features/**/utils/**/*.ts",
        "features/**/hooks/**/*.ts",
        "features/**/services/**/*.ts",
        "features/**/schemas/**/*.ts",
        "features/**/stores/**/*.ts",
        "features/**/errors.ts",
        "features/*/actions/**/*.ts",
        "lib/auth/**/*.ts",
        "lib/users/**/*.ts",
        "lib/connect/**/*.ts",
        "lib/config/**/*.ts",
        "app/api/**/*.ts",
        "proxy.ts",
        "hooks/**/*.ts",
      ],
      exclude: [
        "**/*.d.ts",
        "**/interfaces.ts",
        "**/types.ts",
        "**/constants.ts",
        "**/index.ts",
        "**/__tests__/**",
      ],
      thresholds: {
        statements: 95,
        branches: 95,
        functions: 95,
        lines: 95,
      },
    },
  },
})
