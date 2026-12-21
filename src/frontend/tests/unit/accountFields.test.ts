import { describe, expect, it } from "bun:test";
import { fullNameFits, newPasswordField, userIdFits } from "@/lib/accountFields";

// PRD p.4 FIELDS (WP-13): the same cases as the API's TestUserIDFits and
// TestFullNameFits, so the two sides cannot drift apart.
describe("userIdFits", () => {
  const cases = [
    { name: "letters, digits and dashes", in: "S-2026-104", want: true },
    { name: "one character", in: "a", want: true },
    { name: "32 characters", in: "a".repeat(32), want: true },
    { name: "33 characters", in: "a".repeat(33), want: false },
    { name: "empty", in: "", want: false },
    { name: "a space", in: "S 104", want: false },
    { name: "an underscore", in: "S_104", want: false },
    { name: "a slash", in: "2024/0042", want: false },
    { name: "a non-ASCII letter", in: "Ñ-1", want: false },
    { name: "spaces around are trimmed", in: "  S-1  ", want: true },
  ];
  for (const c of cases) it(c.name, () => expect(userIdFits(c.in)).toBe(c.want));
});

describe("fullNameFits", () => {
  const cases = [
    { name: "a normal name", in: "Bima Pratama", want: true },
    { name: "two characters", in: "Al", want: true },
    { name: "one character", in: "A", want: false },
    { name: "one character with spaces", in: "  A  ", want: false },
    { name: "100 characters", in: "a".repeat(100), want: true },
    { name: "101 characters", in: "a".repeat(101), want: false },
    { name: "counted by character, not byte", in: "É".repeat(100), want: true },
  ];
  for (const c of cases) it(c.name, () => expect(fullNameFits(c.in)).toBe(c.want));
});

describe("newPasswordField", () => {
  const cases = [
    { name: "letters and digits", in: "Tr4inLamp", want: true },
    { name: "seven characters", in: "abc1234", want: false },
    { name: "letters only", in: "abcdefgh", want: false },
    { name: "digits only", in: "12345678", want: false },
    { name: "over 128", in: "a1".repeat(65), want: false },
  ];
  for (const c of cases) it(c.name, () => expect(newPasswordField.safeParse(c.in).success).toBe(c.want));
});
