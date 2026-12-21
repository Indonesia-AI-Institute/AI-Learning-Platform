import axios from "axios";
import { getApiUrl } from "./env";
import { accountCodePath, getAccountCode } from "./errors";
import { loginPathFor } from "./returnTo";

const api = axios.create({
  baseURL: getApiUrl() ?? "http://localhost:8000/api/v1",
  withCredentials: true,
  headers: {
    "Content-Type": "application/json",
  },
});

// Without this guard, concurrent 401s (e.g. auth/me + another request)
// would each trigger window.location.href, looping the redirect.
let isRedirecting = false;

// Test-only escape hatch. In production this flag never needs resetting —
// setting window.location.href ends the page's JS context entirely. But
// Bun's test runner shares one module registry across every test file in
// the run, so this singleton otherwise leaks between files: whichever
// file's tests trigger a 401 first permanently flips it for every file
// that runs after, in the same process — see tests/unit/api.test.ts's
// "api 401 redirect guard" describe block, which calls this in a
// beforeAll to make its own ordering-sensitive assertions immune to
// whatever ran before it in a full `bun test` run.
export function __resetRedirectGuardForTests() {
  isRedirecting = false;
}

api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (typeof window === "undefined" || isRedirecting) {
      return Promise.reject(error);
    }
    if (error.response?.status === 401) {
      if (!window.location.pathname.includes("/login")) {
        isRedirecting = true;
        // A full load, not router.push: this interceptor lives outside React,
        // and the reload drops every cached query of the signed-out user.
        // PRD p.35: back to the same page after signing in again (WP-13).
        window.location.href = loginPathFor(window.location.pathname + (window.location.search ?? ""));
      }
      return Promise.reject(error);
    }
    // A signed-in user whose account was suspended since, or who must set
    // a new password, gets a coded 403 from any route. Sign-in itself is
    // left to the login form, which routes on the same codes.
    const code = getAccountCode(error);
    if (code && !String(error.config?.url ?? "").endsWith("/auth/login")) {
      const target = accountCodePath(code);
      if (!window.location.pathname.startsWith(target.split("?")[0])) {
        isRedirecting = true;
        window.location.href = target;
      }
    }
    return Promise.reject(error);
  }
);

export default api;
