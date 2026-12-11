import { describe, it, expect } from "bun:test";
import {
  classesLabel, figure, isPersonalEmail, literacyResult, passwordFits, requestedLabel, roleLock, whenLabel,
} from "@/lib/adminUsers";
import type { AdminUserLiteracy, RoleOption } from "@/types/admin.types";
import type { UserRole } from "@/types/auth.types";

// D-021 point 4: a hint only, from a fixed list of public mail domains.
describe("isPersonalEmail", () => {
  const cases = [
    { name: "gmail", email: "dewi@gmail.com", want: true },
    { name: "domain case and spaces", email: "dewi@GMAIL.com ", want: true },
    { name: "yahoo Indonesia", email: "a@yahoo.co.id", want: true },
    { name: "school address", email: "budi@sman1-jkt.sch.id", want: false },
    { name: "gmail as a subdomain is not gmail", email: "a@gmail.com.school.id", want: false },
    { name: "no at sign", email: "gmail.com", want: false },
  ];
  for (const c of cases) it(c.name, () => expect(isPersonalEmail(c.email)).toBe(c.want));
});

describe("classesLabel", () => {
  const cases: { name: string; role: UserRole; count?: number; names?: string[]; want: string }[] = [
    { name: "admin reaches every class", role: "admin", want: "All classes" },
    { name: "teacher, one class", role: "teacher", count: 1, want: "1 class" },
    { name: "teacher, several", role: "teacher", count: 4, want: "4 classes" },
    { name: "teacher, none", role: "teacher", count: 0, want: "—" },
    { name: "student, none", role: "student", want: "—" },
    { name: "student, two fit", role: "student", names: ["VII-A", "VII-B"], want: "VII-A, VII-B" },
    { name: "student, the rest counted", role: "student", names: ["A", "B", "C", "D"], want: "A, B +2" },
  ];
  for (const c of cases) {
    it(c.name, () =>
      expect(classesLabel({ role: c.role, class_count: c.count ?? 0, class_names: c.names ?? [] })).toBe(c.want)
    );
  }
});

// PRD p.4 FIELDS, mirroring the API's utils.PasswordFits.
describe("passwordFits", () => {
  const cases = [
    { name: "letters and digits", p: "kelas7a2026", want: true },
    { name: "exactly 8", p: "abcdef12", want: true },
    { name: "7 characters", p: "abcde12", want: false },
    { name: "letters only", p: "abcdefghij", want: false },
    { name: "digits only", p: "1234567890", want: false },
    { name: "non-ASCII letters count", p: "pässwörd1", want: true },
    { name: "empty", p: "", want: false },
  ];
  for (const c of cases) it(c.name, () => expect(passwordFits(c.p)).toBe(c.want));
});

// PRD A-4, D-021: one result; a score only once it is final.
describe("literacyResult", () => {
  const base: AdminUserLiteracy = { status: "not_taken", score: null, max_score: null, percent: null, submitted_at: null };
  const cases: { name: string; l: AdminUserLiteracy | null; want: { value: string; note: string } }[] = [
    { name: "no test for the role", l: null, want: { value: "—", note: "No literacy test for this role" } },
    { name: "not taken", l: base, want: { value: "—", note: "Not taken yet" } },
    { name: "in progress", l: { ...base, status: "in_progress" }, want: { value: "—", note: "In progress" } },
    { name: "grading", l: { ...base, status: "grading" }, want: { value: "—", note: "Waiting for essay grading" } },
    {
      name: "final",
      l: { ...base, status: "final", score: 15, max_score: 20, percent: 75 },
      want: { value: "15 / 20", note: "75%" },
    },
    { name: "final, zero is a score", l: { ...base, status: "final", score: 0, max_score: 20, percent: 0 }, want: { value: "0 / 20", note: "0%" } },
  ];
  for (const c of cases) it(c.name, () => expect(literacyResult(c.l)).toEqual(c.want));
});

describe("roleLock", () => {
  const opt = (role: UserRole, allowed: boolean, reason: string | null = null): RoleOption => ({ role, allowed, reason });
  const cases: { name: string; current: UserRole; options: RoleOption[]; want: string | null }[] = [
    { name: "no options yet", current: "student", options: [], want: null },
    { name: "all open", current: "student", options: [opt("student", true), opt("teacher", true), opt("admin", true)], want: null },
    {
      name: "one other open",
      current: "teacher",
      options: [opt("student", false, "owns 1 class"), opt("teacher", true), opt("admin", true)],
      want: null,
    },
    {
      name: "every other blocked",
      current: "student",
      options: [opt("student", true), opt("teacher", false, "enrolled"), opt("admin", false, "enrolled")],
      want: "enrolled",
    },
  ];
  for (const c of cases) it(c.name, () => expect(roleLock(c.current, c.options)).toBe(c.want));
});

// D-021: a figure with no data behind it is never 0.
describe("figure", () => {
  const cases = [
    { name: "null", n: null, want: "Not available yet" },
    { name: "undefined", n: undefined, want: "Not available yet" },
    { name: "zero is a figure", n: 0, want: "0" },
    { name: "a number", n: 12, want: "12" },
  ];
  for (const c of cases) it(c.name, () => expect(figure(c.n)).toBe(c.want));
});

// Days in Asia/Jakarta: 2026-12-11 10:00 WIB is 03:00 UTC.
describe("whenLabel and requestedLabel", () => {
  const now = new Date("2026-12-11T03:00:00Z");
  const cases = [
    { name: "today", iso: "2026-12-11T02:14:00Z", when: "Today, 09:14", requested: "Requested today, 09:14" },
    { name: "today early in WIB, yesterday in UTC", iso: "2026-12-10T18:30:00Z", when: "Today, 01:30", requested: "Requested today, 01:30" },
    { name: "yesterday", iso: "2026-12-10T05:00:00Z", when: "Yesterday", requested: "Requested yesterday" },
    { name: "earlier", iso: "2026-12-07T05:00:00Z", when: "Mon 7 Dec", requested: "Requested Mon 7 Dec" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(whenLabel(c.iso, now)).toBe(c.when);
      expect(requestedLabel(c.iso, now)).toBe(c.requested);
    });
  }
});
