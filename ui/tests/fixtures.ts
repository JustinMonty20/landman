import { test as base, expect } from "@playwright/test";

// Only deliberately broken API responses in the named recovery scenarios may escape
// the shared network guard. A new test is strict unless added here with its endpoint.
const expectedServerFailures: Array<[string, RegExp, string, RegExp]> = [
  ["auth.spec.ts", /backend failure/, "GET", /^\/api\/me$/],
  ["operator-header.spec.ts", /login and unavailable/, "GET", /^\/api\/me$/],
  ["operator-header.spec.ts", /sign-out/, "POST", /^\/auth\/logout$/],
  [
    "parcel-finder.spec.ts",
    /finder narrows/,
    "GET",
    /^\/api\/v1\/parcels\/lookup$/,
  ],
  ["parcel-evidence.spec.ts", /selected result/, "GET", /\/roads$/],
  ["parcel-notes.spec.ts", /failed create/, "POST", /\/notes$/],
  [
    "parcel-notes-identity.spec.ts",
    /^notes identity: failed$/,
    "GET",
    /^\/api\/v1\/parcels\/[^/]+$/,
  ],
  [
    "property-record-checks.spec.ts",
    /parcel details fail/,
    "GET",
    /^\/api\/v1\/parcels\/[^/]+$/,
  ],
  ["tasks-workflow.spec.ts", /task editor fits/, "POST", /\/tasks$/],
  ["owner-contacts.spec.ts", /research failure/, "POST", /\/research$/],
  [
    "owner-contacts.spec.ts",
    /each uncertain paid attempt|a paid request consumes/,
    "POST",
    /\/contacts$/,
  ],
  [
    "owner-contacts.spec.ts",
    /retry removes its focused button/,
    "GET",
    /\/contacts$/,
  ],
  [
    "leads-refresh.spec.ts",
    /state change keeps board mounted during refresh: (board|column)/,
    "GET",
    /\/api\/me\/crm\/board/,
  ],
  [
    "follow-up-regressions.spec.ts",
    /action refresh supersedes delayed .* error/,
    "GET",
    /\/api\/me\/crm\/tasks/,
  ],
  [
    "follow-up-evidence.spec.ts",
    /selected parcel composes/,
    "POST",
    /\/tasks$/,
  ],
  [
    "favorites.spec.ts",
    /old page rejection|column failure|state-page error/,
    "GET",
    /\/api\/me\/crm\/board/,
  ],
  [
    "favorites.spec.ts",
    /state and parcel dialogs/,
    "POST",
    /\/api\/me\/crm\/states$/,
  ],
  [
    "favorites.spec.ts",
    /state and parcel dialogs/,
    "DELETE",
    /\/api\/me\/crm\/states\//,
  ],
  [
    "favorites-discovery.spec.ts",
    /favorite reads block writes/,
    "GET",
    /\/api\/me\/favorites\//,
  ],
  [
    "favorites-discovery.spec.ts",
    /failed write|favorite reads block writes|saved GET and missing GET/,
    "POST",
    /\/api\/me\/favorites\//,
  ],
  [
    "favorites-discovery.spec.ts",
    /failed write|favorite reads block writes|saved GET and missing GET/,
    "PUT",
    /\/api\/me\/favorites\//,
  ],
  [
    "estate-heirs.spec.ts",
    /combined Owner filter/,
    "GET",
    /\/api\/v1\/parcels/,
  ],
  [
    "evidence-highlights.spec.ts",
    /missing, stale, failed, and mismatched geometry/,
    "GET",
    /\/api\/v1\/parcels\/[^/]+\/evidence$/,
  ],
  [
    "crm-conflict-retry.spec.ts",
    /409 http-503 refresh/,
    "GET",
    /\/api\/me\/favorites\//,
  ],
  [
    "crm-delete-freshness.spec.ts",
    /source 503|failed targeted destination/,
    "GET",
    /\/api\/me\/crm\/states\//,
  ],
];

const expectedSizeLimits: Array<[string, RegExp, RegExp]> = [
  [
    "discovery-evidence.spec.ts",
    /default, combined and cleared county discovery/,
    /^\/api\/v1\/parcels\/map$/,
  ],
  [
    "map-layers.spec.ts",
    /Filters and Layers tabs/,
    /^\/api\/v1\/qualification\/map$/,
  ],
  [
    "evidence-highlights.spec.ts",
    /missing, stale, failed, and mismatched geometry/,
    /^\/api\/v1\/parcels\/[^/]+\/evidence$/,
  ],
];

export const test = base.extend<{ browserChecks: void }>({
  browserChecks: [
    async ({ page }, use, info) => {
      const failures: string[] = [];
      const consoleErrors: Array<{ text: string; url: string }> = [];
      const expectedResourceErrors = new Set<string>();
      const failedLocalRequests = new Set<string>();
      const origin = new URL(info.project.use.baseURL!).origin;
      // Never depend on a developer's API, credentials, or database for browser tests.
      // Tests that need successful data register their own, later (higher-priority) routes.
      await page.route("**/api/**", (route) => route.fulfill({ status: 404 }));
      await page.route("**/auth/**", (route) => route.fulfill({ status: 404 }));
      await page.route("**/*", (route) => {
        const url = new URL(route.request().url());
        if (
          ["http:", "https:"].includes(url.protocol) &&
          url.origin !== origin
        )
          return route.abort();
        return route.fallback();
      });
      page.on("requestfailed", (request) => {
        const url = new URL(request.url());
        if (request.failure()?.errorText !== "net::ERR_FAILED") return;
        if (url.origin === origin && /^\/(?:api|auth)\//.test(url.pathname))
          failedLocalRequests.add(request.url());
        if (
          info.file.endsWith("/operator-header.spec.ts") &&
          info.title.includes("photo failure") &&
          url.hostname === "lh3.googleusercontent.com" &&
          url.pathname === "/a/fixture"
        )
          failedLocalRequests.add(request.url());
      });
      page.on("pageerror", (error) =>
        failures.push(`Uncaught error: ${error.message}`),
      );
      page.on("console", (message) => {
        if (message.type() === "error")
          consoleErrors.push({
            text: message.text(),
            url: message.location().url,
          });
      });
      page.on("request", (request) => {
        const url = new URL(request.url());
        if (url.protocol === "http:" || url.protocol === "https:") {
          // A failed profile photo is intentionally exercised by this one header test.
          if (
            url.origin !== origin &&
            url.hostname !== "tiles.openfreemap.org" &&
            !(
              info.file.endsWith("/operator-header.spec.ts") &&
              /photo failure|fixture photo loads/.test(info.title) &&
              url.hostname === "lh3.googleusercontent.com" &&
              url.pathname === "/a/fixture"
            )
          ) {
            failures.push(
              `External request: ${request.method()} ${request.url()}`,
            );
          }
        }
      });
      page.on("response", (response) => {
        const request = response.request();
        const url = new URL(response.url());
        if (
          response.status() === 413 &&
          expectedSizeLimits.some(
            ([file, title, path]) =>
              info.file.endsWith(`/${file}`) &&
              title.test(info.title) &&
              request.method() === "GET" &&
              path.test(url.pathname),
          )
        )
          expectedResourceErrors.add(response.url());
        if (response.status() < 500) return;
        if (
          !expectedServerFailures.some(
            ([file, title, method, path]) =>
              info.file.endsWith(`/${file}`) &&
              title.test(info.title) &&
              request.method() === method &&
              path.test(url.pathname) &&
              [500, 503].includes(response.status()),
          )
        )
          failures.push(
            `HTTP ${response.status()}: ${request.method()} ${response.url()}`,
          );
        else expectedResourceErrors.add(response.url());
      });
      await use();
      // Scrolling within a panel is allowed; the document itself must fit the viewport.
      if (!page.isClosed()) {
        const overflow = await page
          .evaluate(() => ({
            width: document.documentElement.scrollWidth,
            viewport: document.documentElement.clientWidth,
          }))
          .catch(() => null);
        if (overflow && overflow.width > overflow.viewport + 1)
          failures.push(
            `Document overflow: ${overflow.width}px > ${overflow.viewport}px`,
          );
      }
      for (const { text, url } of consoleErrors) {
        // Chromium also prints a resource diagnostic for expected HTTP failures.
        const apiPath =
          url.startsWith(origin) &&
          /^\/(?:api|auth)\//.test(new URL(url).pathname);
        const expectedApiStatus =
          apiPath && /\b(?:401|403|404|409|422)\b/.test(text);
        const blockedResource =
          text.includes("net::ERR_FAILED") &&
          (failedLocalRequests.has(url) ||
            url.startsWith("https://tiles.openfreemap.org/"));
        if (
          /^Failed (?:to )?load resource:/.test(text) &&
          (expectedResourceErrors.has(url) ||
            expectedApiStatus ||
            blockedResource)
        )
          continue;
        failures.push(`Console error: ${text} (${url})`);
      }
      expect(failures, "Shared browser checks").toEqual([]);
    },
    { auto: true },
  ],
});
export { expect };
export type { Page, Route, Locator } from "@playwright/test";
