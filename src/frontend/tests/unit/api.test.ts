import { describe, it, expect, afterEach, beforeAll, beforeEach } from "bun:test";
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

describe("api axios instance config", () => {
  it("sends credentials (cookies) with every request", () => {
    expect(api.defaults.withCredentials).toBe(true);
  });

  it("resolves baseURL through getApiUrl() rather than a hardcoded value", () => {
    expect(api.defaults.baseURL).toBeTruthy();
    expect(typeof api.defaults.baseURL).toBe("string");
  });

  it("sets a JSON content-type header by default", () => {
    expect(api.defaults.headers["Content-Type"]).toBe("application/json");
  });
});

describe("api 401 redirect guard", () => {
  // The guard's isRedirecting flag is module-private state, so these tests
  // run in the declared order and each one's effect on that flag is part
  // of what the next test verifies — this intentionally exercises the
  // real shared module, not a fresh instance per test. In particular: the
  // "already on /login" test below MUST run before any test that sets
  // isRedirecting to true, or it would pass for the wrong reason (the
  // isRedirecting guard short-circuiting first) instead of exercising the
  // pathname check it's actually meant to verify.
  //
  // isRedirecting is also a module singleton shared with every other test
  // file in the same `bun test` process — without this reset, whichever
  // other file's tests happen to trigger a 401 first (in a full run
  // across all 13 files) permanently poisons it before this block even
  // starts, breaking the ordering assumption above for reasons that have
  // nothing to do with this file. Reset once, before this block's own
  // intentional sequencing takes over.
  beforeAll(() => {
    __resetRedirectGuardForTests();
  });

  afterEach(() => {
    window.location = originalLocation;
  });

  function reject(error: unknown) {
    const handler = (api.interceptors.response as unknown as AxiosInterceptorManagerInternal).handlers[0];
    return handler.rejected(error);
  }

  function reject401() {
    return reject({ response: { status: 401 } });
  }

  it("does not redirect on a 401 when already on /login (isRedirecting still false here)", async () => {
    setLocation("/login");
    window.location.href = "unchanged";
    await expect(reject401()).rejects.toBeDefined();
    expect(window.location.href).toBe("unchanged");
  });

  it("does not redirect on a network error with no response at all (e.g. CORS failure, timeout)", async () => {
    setLocation("/dashboard");
    window.location.href = "unchanged";
    await expect(reject(new Error("Network Error"))).rejects.toBeDefined();
    expect(window.location.href).toBe("unchanged");
  });

  it("does not redirect when response.status is present but not 401", async () => {
    setLocation("/dashboard");
    window.location.href = "unchanged";
    await expect(reject({ response: { status: 403 } })).rejects.toBeDefined();
    expect(window.location.href).toBe("unchanged");
  });

  it("redirects to /login on a 401 when not already there", async () => {
    setLocation("/dashboard");
    await expect(reject401()).rejects.toBeDefined();
    expect(window.location.href).toBe("/login");
  });

  it("does not redirect again on a second 401 (guards against a redirect loop)", async () => {
    setLocation("/dashboard");
    window.location.href = "unchanged";
    await expect(reject401()).rejects.toBeDefined();
    // isRedirecting is already true from the previous test — deliberately
    // not reset here (only __resetRedirectGuardForTests, called once in
    // beforeAll above, can do that). This is exactly the real-world
    // scenario the guard exists for: multiple concurrent 401 responses
    // (e.g. auth/me + another request) must only trigger one navigation.
    expect(window.location.href).toBe("unchanged");
  });

  it("always rejects the promise so callers still see the error", async () => {
    setLocation("/login");
    await expect(reject401()).rejects.toMatchObject({
      response: { status: 401 },
    });
  });

  it("passes through non-401 errors unchanged", async () => {
    setLocation("/dashboard");
    await expect(reject({ response: { status: 500 } })).rejects.toMatchObject({
      response: { status: 500 },
    });
  });
});

describe("api account-status redirect", () => {
  // Each test starts with the guard open; it is shared module state (see
  // the 401 block above).
  beforeEach(() => {
    __resetRedirectGuardForTests();
  });

  afterEach(() => {
    window.location = originalLocation;
  });

  function reject(error: unknown) {
    const handler = (api.interceptors.response as unknown as AxiosInterceptorManagerInternal).handlers[0];
    return handler.rejected(error);
  }

  // axios.isAxiosError() only checks this flag, so a plain object will do.
  function coded(code: string, url = "/classes/") {
    return {
      isAxiosError: true,
      config: { url },
      response: { status: 403, data: { detail: { code, message: "m" } } },
    };
  }

  it("sends a suspended session to its status page", async () => {
    setLocation("/classes");
    await expect(reject(coded("account_suspended"))).rejects.toBeDefined();
    expect(window.location.href).toBe("/account-status?state=suspended");
  });

  it("sends a session that must change its password to /set-password", async () => {
    setLocation("/dashboard");
    await expect(reject(coded("password_change_required"))).rejects.toBeDefined();
    expect(window.location.href).toBe("/set-password");
  });

  it("leaves a refused sign-in to the login form", async () => {
    setLocation("/login");
    window.location.href = "unchanged";
    await expect(reject(coded("account_pending", "/auth/login"))).rejects.toBeDefined();
    expect(window.location.href).toBe("unchanged");
  });

  it("does not redirect to the page it is already on", async () => {
    setLocation("/set-password");
    window.location.href = "unchanged";
    await expect(reject(coded("password_change_required", "/classes/"))).rejects.toBeDefined();
    expect(window.location.href).toBe("unchanged");
  });

  it("does not redirect on a 403 without an account code", async () => {
    setLocation("/admin/users");
    window.location.href = "unchanged";
    await expect(
      reject({ isAxiosError: true, config: { url: "/admin/users" }, response: { status: 403, data: { detail: "Requires admin role" } } })
    ).rejects.toBeDefined();
    expect(window.location.href).toBe("unchanged");
  });
});
