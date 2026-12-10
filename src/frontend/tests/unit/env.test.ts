import { describe, it, expect, beforeEach, afterEach } from "bun:test";
import { getApiUrl } from "@/lib/env";

const ORIGINAL_ENV_VAR = process.env.NEXT_PUBLIC_API_URL;

describe("getApiUrl", () => {
  beforeEach(() => {
    delete window.__ENV__;
    delete process.env.NEXT_PUBLIC_API_URL;
  });

  afterEach(() => {
    delete window.__ENV__;
    if (ORIGINAL_ENV_VAR === undefined) {
      delete process.env.NEXT_PUBLIC_API_URL;
    } else {
      process.env.NEXT_PUBLIC_API_URL = ORIGINAL_ENV_VAR;
    }
  });

  // window.__ENV__ is what entrypoint.sh injects at container runtime;
  // process.env is the server-side fallback. entrypoint.sh's
  // `${NEXT_PUBLIC_API_URL:-}` writes an empty string, not an absent key,
  // when the variable is unset, so an empty value must fall back too.
  const RUNTIME = "https://runtime.example.com/api/v1";
  const SSR = "https://ssr.example.com/api/v1";
  const cases: { name: string; runtime?: Record<string, string>; env?: string; want: string }[] = [
    { name: "runtime value", runtime: { NEXT_PUBLIC_API_URL: RUNTIME }, want: RUNTIME },
    { name: "runtime wins over build time", runtime: { NEXT_PUBLIC_API_URL: RUNTIME }, env: "https://buildtime.example.com/api/v1", want: RUNTIME },
    { name: "no window.__ENV__ (server-side rendering)", env: SSR, want: SSR },
    { name: "window.__ENV__ without the key", runtime: {}, env: SSR, want: SSR },
    { name: "window.__ENV__ with an empty value", runtime: { NEXT_PUBLIC_API_URL: "" }, env: SSR, want: SSR },
    { name: "nothing set: the localhost default", want: "http://localhost:8000/api/v1" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      if (c.runtime) window.__ENV__ = c.runtime;
      if (c.env) process.env.NEXT_PUBLIC_API_URL = c.env;
      expect(getApiUrl()).toBe(c.want);
    });
  }
});
