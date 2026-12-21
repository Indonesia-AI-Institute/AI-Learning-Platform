import { describe, expect, it } from "bun:test";
import { loginPathFor, nextFromLocation, safeNext } from "@/lib/returnTo";

// PRD p.35 (WP-13): after signing in again, back to the same page; only a
// same-site path is followed.
describe("safeNext", () => {
  const cases: { name: string; raw: string | null; want: string | null }[] = [
    { name: "a page", raw: "/classes/abc?tab=tasks", want: "/classes/abc?tab=tasks" },
    { name: "the root", raw: "/", want: "/" },
    { name: "missing", raw: null, want: null },
    { name: "empty", raw: "", want: null },
    { name: "another site", raw: "https://evil.example/", want: null },
    { name: "protocol-relative", raw: "//evil.example", want: null },
    { name: "backslash trick", raw: "/\\evil.example", want: null },
    { name: "backslash inside", raw: "/a\\b", want: null },
    { name: "javascript scheme", raw: "javascript:alert(1)", want: null },
    { name: "newline", raw: "/a\nb", want: null },
    { name: "the login page", raw: "/login?next=/x", want: null },
    { name: "register", raw: "/register", want: null },
    { name: "set-password", raw: "/set-password", want: null },
    { name: "a page that only starts like login", raw: "/loginhelp", want: "/loginhelp" },
  ];
  for (const c of cases) it(c.name, () => expect(safeNext(c.raw)).toBe(c.want));
});

describe("loginPathFor", () => {
  const cases: { name: string; current: string; want: string }[] = [
    { name: "a page", current: "/classes/abc?tab=tasks", want: "/login?next=%2Fclasses%2Fabc%3Ftab%3Dtasks" },
    { name: "the root goes plain", current: "/", want: "/login" },
    { name: "the login page goes plain", current: "/login", want: "/login" },
  ];
  for (const c of cases) it(c.name, () => expect(loginPathFor(c.current)).toBe(c.want));
});

describe("nextFromLocation", () => {
  const cases: { name: string; search: string; want: string | null }[] = [
    { name: "encoded page", search: "?next=%2Fclasses%2Fabc%3Ftab%3Dtasks", want: "/classes/abc?tab=tasks" },
    { name: "none", search: "", want: null },
    { name: "another site", search: "?next=https%3A%2F%2Fevil.example", want: null },
  ];
  for (const c of cases) it(c.name, () => expect(nextFromLocation(c.search)).toBe(c.want));
});
