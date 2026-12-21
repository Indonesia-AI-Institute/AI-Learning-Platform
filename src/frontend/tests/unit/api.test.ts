import { describe, it, expect, afterEach } from "bun:test";
import api, { __resetRedirectGuardForTests } from "@/lib/api";

// axios doesn't expose its registered interceptors publicly; this is the
// documented shape of its internal handlers array, just enough to invoke
// the rejected-branch callback directly without a real network call.
interface AxiosInterceptorManagerInternal {
  handlers: Array<{ rejected: (error: unknown) => Promise<never> }>;
}

// api.ts's redirect guard reads/writes window.location — happy-dom's real
// Location object rejects programmatic navigation in a test environment,
// so it's swapped for a plain mutable object for the scope of this file.
const originalLocation = window.location;

function setLocation(pathname: string) {
  // @ts-expect-error — intentionally replacing the whole object
  delete window.location;
  window.location = {
    pathname,
    href: `http://localhost${pathname}`,
  } as unknown as Location;
}

function reject(error: unknown) {
  const handler = (api.interceptors.response as unknown as AxiosInterceptorManagerInternal).handlers[0];
  return handler.rejected(error);
}

describe("api axios instance config", () => {
  const cases: { name: string; got: () => unknown; want: unknown }[] = [
    { name: "sends credentials (cookies) with every request", got: () => api.defaults.withCredentials, want: true },
    // getApiUrl() always yields a URL, never an inlined "undefined".
    { name: "baseURL comes from getApiUrl()", got: () => typeof api.defaults.baseURL === "string" && api.defaults.baseURL.length > 0, want: true },
    { name: "JSON content type by default", got: () => api.defaults.headers["Content-Type"], want: "application/json" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(c.got()).toBe(c.want));
  }
});

// A 401 sends the user to /login once: not from /login itself, not for a
// network error or another status, and not again while a redirect is under
// way (several requests fail with 401 at once). A coded 403 sends the user
// to the page for that code, except from the login form, from that page
// itself, or for a plain role check. The promise always rejects, so
// callers still see the error.
//
// The guard is module state shared with every test file in the run, so
// each case starts from a reset guard and, when "tripped", first trips it
// with a 401 of its own.
describe("api redirect guard", () => {
  // axios.isAxiosError() only checks this flag, so a plain object will do.
  const coded = (code: string, url = "/classes/") => ({
    isAxiosError: true,
    config: { url },
    response: { status: 403, data: { detail: { code, message: "m" } } },
  });
  const cases: { name: string; path: string; error: unknown; tripped?: boolean; want: string; status?: number }[] = [
    { name: "401 on /login stays", path: "/login", error: { response: { status: 401 } }, want: "unchanged", status: 401 },
    { name: "network error stays", path: "/dashboard", error: new Error("Network Error"), want: "unchanged" },
    { name: "403 without a code stays", path: "/dashboard", error: { response: { status: 403 } }, want: "unchanged", status: 403 },
    { name: "500 passes through", path: "/dashboard", error: { response: { status: 500 } }, want: "unchanged", status: 500 },
    { name: "401 goes to /login, back here after (PRD p.35)", path: "/dashboard", error: { response: { status: 401 } }, want: "/login?next=%2Fdashboard", status: 401 },
    { name: "second 401 does not redirect again", path: "/dashboard", error: { response: { status: 401 } }, tripped: true, want: "unchanged", status: 401 },
    { name: "suspended session to its status page", path: "/classes", error: coded("account_suspended"), want: "/account-status?state=suspended", status: 403 },
    { name: "password change to /set-password", path: "/dashboard", error: coded("password_change_required"), want: "/set-password", status: 403 },
    { name: "refused sign-in left to the login form", path: "/login", error: coded("account_pending", "/auth/login"), want: "unchanged", status: 403 },
    { name: "already on the page", path: "/set-password", error: coded("password_change_required"), want: "unchanged", status: 403 },
    { name: "literacy gate to /literacy-test (G-2)", path: "/classes", error: coded("literacy_test_required"), want: "/literacy-test", status: 403 },
    { name: "already on the literacy test", path: "/literacy-test", error: coded("literacy_test_required"), want: "unchanged", status: 403 },
    {
      name: "role check 403 stays",
      path: "/admin/users",
      error: { isAxiosError: true, config: { url: "/admin/users" }, response: { status: 403, data: { detail: "Requires admin role" } } },
      want: "unchanged",
      status: 403,
    },
  ];

  afterEach(() => {
    window.location = originalLocation;
  });

  for (const c of cases) {
    it(c.name, async () => {
      __resetRedirectGuardForTests();
      setLocation(c.path);
      if (c.tripped) await reject({ response: { status: 401 } }).catch(() => undefined);
      // eslint-disable-next-line @next/next/no-location-assign-relative-destination -- a sentinel, not navigation
      window.location.href = "unchanged";
      const result = expect(reject(c.error)).rejects;
      if (c.status) await result.toMatchObject({ response: { status: c.status } });
      else await result.toBeDefined();
      expect(window.location.href).toBe(c.want);
    });
  }
});
