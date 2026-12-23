import { defineConfig } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTypescript from "eslint-config-next/typescript";

export default defineConfig([...nextVitals, ...nextTypescript,
  {
    // These classic scripts are joined at /experience.js and share top-level names.
    files: ["public/demo/*.js"],
    languageOptions: { parserOptions: { sourceType: "script" } },
    rules: { "@typescript-eslint/no-unused-vars": ["warn", { vars: "local" }] },
  },
]);
