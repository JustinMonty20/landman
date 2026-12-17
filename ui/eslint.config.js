import tseslint from "typescript-eslint";

export default tseslint.config(
  {
    files: ["tests/**/*.spec.ts"],
    languageOptions: { parser: tseslint.parser },
    rules: {
      "no-restricted-imports": [
        "error",
        {
          paths: [
            {
              name: "@playwright/test",
              message:
                "Use ./fixtures so shared browser checks cannot be bypassed.",
            },
          ],
        },
      ],
    },
  },
  ...tseslint.configs.recommendedTypeChecked.map((config) => ({
    ...config,
    files: ["tests/fixtures.ts", "tests/accessibility.spec.ts"],
  })),
  {
    files: ["tests/fixtures.ts", "tests/accessibility.spec.ts"],
    languageOptions: { parserOptions: { project: "./tsconfig.lint.json" } },
    rules: {
      "@typescript-eslint/no-floating-promises": "error",
      "@typescript-eslint/no-unsafe-assignment": "error",
      "@typescript-eslint/no-unsafe-call": "error",
      "@typescript-eslint/no-unsafe-member-access": "error",
      "@typescript-eslint/no-unsafe-return": "error",
    },
  },
);
