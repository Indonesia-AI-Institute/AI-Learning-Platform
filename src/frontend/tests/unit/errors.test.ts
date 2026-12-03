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

describe("getAccountCode", () => {
  for (const code of ["account_pending", "account_rejected", "account_suspended", "password_change_required"]) {
    it(`reads ${code} from a 403`, () => {
      expect(getAccountCode(axiosError(403, { detail: { code, message: "m" } }))).toBe(code);
    });
  }

  it("ignores a code it does not know", () => {
    expect(getAccountCode(axiosError(403, { detail: { code: "account_deleted", message: "m" } }))).toBeNull();
  });

  it("ignores a plain-string 403, such as a role check", () => {
    expect(getAccountCode(axiosError(403, { detail: "Requires admin role" }))).toBeNull();
  });

  it("ignores a known code on any status but 403", () => {
    expect(getAccountCode(axiosError(400, { detail: { code: "account_pending", message: "m" } }))).toBeNull();
  });

  it("ignores errors that are not from axios", () => {
    expect(getAccountCode(new Error("boom"))).toBeNull();
    expect(getAccountCode(null)).toBeNull();
  });
});

describe("accountCodePath", () => {
  it("sends a password change to /set-password", () => {
    expect(accountCodePath("password_change_required")).toBe("/set-password");
  });

  it("sends each account status to its status page", () => {
    expect(accountCodePath("account_pending")).toBe("/account-status?state=pending");
    expect(accountCodePath("account_rejected")).toBe("/account-status?state=rejected");
    expect(accountCodePath("account_suspended")).toBe("/account-status?state=suspended");
  });
});

describe("getErrorMessage", () => {
  it("reads the message of a coded detail", () => {
    const err = axiosError(403, { detail: { code: "account_suspended", message: "Your account has been suspended." } });
    expect(getErrorMessage(err, "fallback")).toBe("Your account has been suspended.");
  });

  it("still reads a string detail and a 422 list", () => {
    expect(getErrorMessage(axiosError(400, { detail: "Bad" }), "f")).toBe("Bad");
    expect(getErrorMessage(axiosError(422, { detail: [{ msg: "a" }, { msg: "b" }] }), "f")).toBe("a, b");
  });

  it("falls back for an object detail without a message", () => {
    expect(getErrorMessage(axiosError(403, { detail: { code: "x" } }), "fallback")).toBe("fallback");
  });
});
