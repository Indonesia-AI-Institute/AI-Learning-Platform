import axios from "axios";
import { z } from "zod";

import { PASSWORD_RULE, passwordFits } from "@/lib/adminUsers";

// PRD p.4 FIELDS (WP-13), mirroring the API's utils/account_fields.go and
// utils/password_rule.go: checked here only to say so before the request;
// the API checks again with the same words.

export const USER_ID_MAX = 32;
export const USER_ID_RULE = "User ID can have at most 32 characters: letters, digits and dashes.";
export const FULL_NAME_RULE = "Name must be 2 to 100 characters.";

export function userIdFits(id: string): boolean {
  return /^[A-Za-z0-9-]{1,32}$/.test(id.trim());
}

export function fullNameFits(name: string): boolean {
  const n = [...name.trim()].length;
  return n >= 2 && n <= 100;
}

export const fullNameField = (required: string) =>
  z.string().trim().min(1, required).refine(fullNameFits, FULL_NAME_RULE);

export const userIdField = (required: string) =>
  z.string().trim().min(1, required).refine(userIdFits, USER_ID_RULE);

export const newPasswordField = z.string().max(128).refine(passwordFits, PASSWORD_RULE);

/** The API's words for an email or ID another account has (PRD AS-1). */
export const TAKEN_MESSAGE = "Already used by another account";

export type AccountField = "full_name" | "email" | "id_number";

/**
 * The refused fields of a 422 whose detail locates them in the body
 * (["body", "email"]), so a form can show each message under its field.
 * Empty for any other error.
 */
export function fieldErrors(error: unknown): { field: AccountField; message: string }[] {
  if (!axios.isAxiosError(error) || error.response?.status !== 422) return [];
  const detail = error.response.data?.detail;
  if (!Array.isArray(detail)) return [];
  const out: { field: AccountField; message: string }[] = [];
  for (const item of detail) {
    const loc = item?.loc;
    const field = Array.isArray(loc) && loc[0] === "body" ? loc[1] : null;
    if ((field === "full_name" || field === "email" || field === "id_number") && typeof item.msg === "string") {
      out.push({ field, message: item.msg });
    }
  }
  return out;
}
