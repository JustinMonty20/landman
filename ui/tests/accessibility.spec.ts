import AxeBuilder from "@axe-core/playwright";
import { test, expect } from "./fixtures";

for (const [name, route, status] of [
  ["sign-in", "/", 401],
  ["coverage", "/coverage", 200],
] as const) {
  test(`${name} has no critical or serious axe accessibility violations`, async ({
    page,
  }, info) => {
    await page.route("**/api/me", (handler) =>
      handler.fulfill(
        status === 401
          ? { status: 401 }
          : {
              json: {
                id: "fixture",
                email: "buyer@example.test",
                name: "Buyer",
              },
            },
      ),
    );
    await page.goto(route);
    await expect(page.getByRole("main")).toBeVisible();
    await expect(page).toHaveTitle(status === 200 ? "Landman · County coverage" : "Landman");
    if (status === 200) {
      await expect(page.getByRole("link", { name: /Show on map: Union County/ })).toBeVisible();
    } else {
      await expect(page.getByRole("link", { name: "Sign in with Google" })).toBeVisible();
    }
    await page.screenshot({ path: info.outputPath(name + ".png"), fullPage: true });
    const results = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
    expect(
      results.violations
        .filter((violation) =>
          ["critical", "serious"].includes(violation.impact ?? ""),
        )
        .map((violation) => ({
          id: violation.id,
          nodes: violation.nodes.map((node) => node.target),
        })),
    ).toEqual([]);
  });
}
