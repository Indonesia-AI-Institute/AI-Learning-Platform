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
