import { describe, it, expect } from "bun:test";
import { AxiosError, AxiosHeaders } from "axios";
import { accountCodePath, getAccountCode, getErrorMessage } from "@/lib/errors";

function axiosError(status: number, data: unknown) {
  return new AxiosError("failed", String(status), undefined, undefined, {
    status,
    statusText: "",
    headers: {},
    config: { headers: new AxiosHeaders() },
    data,
  });
}

// A coded 403 routes the user (rule 4); anything else is not a code.
describe("getAccountCode", () => {
  const cases: { name: string; err: unknown; want: string | null }[] = [
    ...["account_pending", "account_rejected", "account_suspended", "password_change_required", "literacy_test_required"].map((code) => ({
      name: `reads ${code} from a 403`,
      err: axiosError(403, { detail: { code, message: "m" } }) as unknown,
      want: code as string | null,
    })),
    { name: "unknown code", err: axiosError(403, { detail: { code: "account_deleted", message: "m" } }), want: null },
    { name: "plain-string 403, such as a role check", err: axiosError(403, { detail: "Requires admin role" }), want: null },
    { name: "known code on another status", err: axiosError(400, { detail: { code: "account_pending", message: "m" } }), want: null },
    { name: "not from axios", err: new Error("boom"), want: null },
    { name: "null", err: null, want: null },
  ];
  for (const c of cases) {
    it(c.name, () => expect(getAccountCode(c.err)).toBe(c.want));
  }
});

describe("accountCodePath", () => {
  const cases: { code: Parameters<typeof accountCodePath>[0]; want: string }[] = [
    { code: "password_change_required", want: "/set-password" },
    { code: "literacy_test_required", want: "/literacy-test" },
    { code: "account_pending", want: "/account-status?state=pending" },
    { code: "account_rejected", want: "/account-status?state=rejected" },
    { code: "account_suspended", want: "/account-status?state=suspended" },
  ];
  for (const c of cases) {
    it(c.code, () => expect(accountCodePath(c.code)).toBe(c.want));
  }
});

describe("getErrorMessage", () => {
  const cases: { name: string; err: unknown; want: string }[] = [
    {
      name: "message of a coded detail",
      err: axiosError(403, { detail: { code: "account_suspended", message: "Your account has been suspended." } }),
      want: "Your account has been suspended.",
    },
    { name: "string detail", err: axiosError(400, { detail: "Bad" }), want: "Bad" },
    { name: "422 list joined", err: axiosError(422, { detail: [{ msg: "a" }, { msg: "b" }] }), want: "a, b" },
    { name: "object detail without a message falls back", err: axiosError(403, { detail: { code: "x" } }), want: "fallback" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(getErrorMessage(c.err, "fallback")).toBe(c.want));
  }
});
