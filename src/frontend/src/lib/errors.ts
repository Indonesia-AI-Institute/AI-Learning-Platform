import axios from "axios";
import type { AccountCode } from "@/types/auth.types";

const ACCOUNT_CODES: readonly AccountCode[] = [
  "account_pending",
  "account_rejected",
  "account_suspended",
  "password_change_required",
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
// rejected or suspended, or it must set a new password first. null for any
// other error.
export function getAccountCode(error: unknown): AccountCode | null {
  if (!axios.isAxiosError(error) || error.response?.status !== 403) return null;
  const code = error.response.data?.detail?.code;
  return ACCOUNT_CODES.includes(code) ? code : null;
}

// Where a user with that code is sent.
export function accountCodePath(code: AccountCode): string {
  return code === "password_change_required"
    ? "/set-password"
    : `/account-status?state=${code.replace("account_", "")}`;
}
