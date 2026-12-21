import { describe, it, expect } from "bun:test";
import { NextRequest } from "next/server";
import { proxy, config } from "@/proxy";

// Presence-only check (rule 2): the signed-out pages are public by exact
// pathname (no prefix, trailing slash or case variants; the query string
// is not part of it); everything else, /set-password included, needs an
// access_token cookie, whatever its value, and otherwise gets a 307 to
// /login on the request's own host and port, with ?next= the page asked
// for (PRD p.35, WP-13). Validity is the API's job.
describe("proxy — route guard", () => {
  const LOGIN = "http://localhost:3000/login";
  const cases: { name: string; url: string; cookies?: Record<string, string>; location: string | null }[] = [
    { name: "/login with no cookie", url: "/login", location: null },
    { name: "/account-status with no cookie", url: "/account-status", location: null },
    { name: "/setup with no cookie", url: "/setup", location: null },
    { name: "/register with no cookie", url: "/register", location: null },
    { name: "/login with a query string", url: "/login?from=%2Fdashboard", location: null },
    { name: "/set-password needs the session", url: "/set-password", location: LOGIN },
    { name: "protected path with no cookie, back there after sign-in", url: "/dashboard", location: `${LOGIN}?next=%2Fdashboard` },
    { name: "nested protected path", url: "/tasks/abc-123/edit", location: `${LOGIN}?next=%2Ftasks%2Fabc-123%2Fedit` },
    { name: "the query string comes along", url: "/classes/abc?tab=tasks", location: `${LOGIN}?next=%2Fclasses%2Fabc%3Ftab%3Dtasks` },
    { name: "root", url: "/", location: LOGIN },
    { name: "a prefix of a public path is not public", url: "/login-history", location: `${LOGIN}?next=%2Flogin-history` },
    { name: "trailing slash is another path", url: "/login/", location: LOGIN },
    { name: "path casing matters", url: "/Login", location: `${LOGIN}?next=%2FLogin` },
    { name: "with a token", url: "/dashboard", cookies: { access_token: "some.jwt.value" }, location: null },
    { name: "with a garbage token", url: "/dashboard", cookies: { access_token: "garbage" }, location: null },
    { name: "with an empty token", url: "/dashboard", cookies: { access_token: "" }, location: null },
    { name: "other cookies only", url: "/dashboard", cookies: { session_id: "unrelated-value", theme: "dark" }, location: `${LOGIN}?next=%2Fdashboard` },
    { name: "redirect keeps the host and port", url: "http://example.com:4000/dashboard", location: "http://example.com:4000/login?next=%2Fdashboard" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const request = new NextRequest(c.url.startsWith("http") ? c.url : `http://localhost:3000${c.url}`);
      // Not through the constructor's `headers` option: happy-dom's global
      // Headers polyfill breaks NextRequest's own header parsing, so a
      // Cookie header set that way is never seen by request.cookies.
      for (const [k, v] of Object.entries(c.cookies ?? {})) request.cookies.set(k, v);
      const response = proxy(request);
      expect(response.headers.get("location")).toBe(c.location);
      expect(response.status).toBe(c.location ? 307 : 200);
    });
  }
});

describe("proxy — matcher config", () => {
  const cases = ["api", "_next/static", "_next/image", "favicon.ico", "env-config.js"];
  for (const part of cases) {
    it(`excludes ${part}`, () => expect(config.matcher[0]).toContain(part));
  }
});
