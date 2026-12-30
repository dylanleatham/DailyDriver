import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [react()],
  test: {
    environment: "jsdom",
    css: true,
    include: ["test/**/*.test.tsx"],
    coverage: { provider: "v8", include: ["src/**/*.{ts,tsx}"] },
  },
});
