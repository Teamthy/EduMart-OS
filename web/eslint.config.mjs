import { FlatCompat } from "@eslint/eslintrc";

const compat = new FlatCompat({ baseDirectory: import.meta.dirname });

const config = [
  { ignores: [".next/**", "node_modules/**", "lib/api/schema.d.ts", "next-env.d.ts", "playwright-report/**", "test-results/**", "public/sw.js"] },
  ...compat.extends("next/core-web-vitals", "next/typescript"),
];

export default config;
