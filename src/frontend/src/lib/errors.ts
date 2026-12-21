import axios from "axios";
import type { AccountCode } from "@/types/auth.types";

const ACCOUNT_CODES: readonly AccountCode[] = [
  "account_pending",
  "account_rejected",
  "account_suspended",
  "password_change_required",
  "literacy_test_required",
];

// Every mutation's onError handler in this app extracts the backend's
// error body the same way — centralized here so that logic isn't
// reimplemented (and untyped, via `err: any`) at every call site.
// axios.isAxiosError() narrows without needing an explicit cast.
//
// `detail` is a plain string for most errors, a list of pydantic
// validation-error objects ({msg: string, ...}) for a 422, or a
// {code, message} object for an account that may not continue (see
// getAccountCode) — every shape gives the call site a readable message.
export function getErrorMessage(error: unknown, fallback: string): string {
  if (axios.isAxiosError(error)) {
    const detail = error.response?.data?.detail;

    if (typeof detail === "string") return detail;

    if (detail && typeof detail === "object" && !Array.isArray(detail) && typeof detail.message === "string") {
      return detail.message;
    }

    if (Array.isArray(detail)) {
      const messages = detail
        .map((item) =>
          item && typeof item === "object" && "msg" in item
            ? String((item as { msg: unknown }).msg)
            : null
        )
        .filter((msg): msg is string => msg !== null);
      if (messages.length > 0) return messages.join(", ");
    }
  }
  return fallback;
}

// The code of a 403 that says the account may not continue: pending,
// rejected or suspended, it must set a new password first, or a student
// must take the literacy test first (G-2). null for any other error.
export function getAccountCode(error: unknown): AccountCode | null {
  if (!axios.isAxiosError(error) || error.response?.status !== 403) return null;
  const code = error.response.data?.detail?.code;
  return ACCOUNT_CODES.includes(code) ? code : null;
}

// A 403 that means "not yours to see" (another teacher's class, a class the
// student has not joined), not an account state: the page shows NoAccess
// (PRD p.35, WP-13b).
export function isForbidden(error: unknown): boolean {
  return axios.isAxiosError(error) && error.response?.status === 403 && getAccountCode(error) === null;
}

// Where a user with that code is sent.
export function accountCodePath(code: AccountCode): string {
  if (code === "password_change_required") return "/set-password";
  if (code === "literacy_test_required") return LITERACY_TEST_PATH;
  return `/account-status?state=${code.replace("account_", "")}`;
}

/** The literacy test page, where a held student is sent (PRD p.21–22). */
export const LITERACY_TEST_PATH = "/literacy-test";
