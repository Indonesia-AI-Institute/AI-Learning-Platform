import { describe, it, expect } from "bun:test";
import {
  aiLiteracy, classesLabel, createdLine, detailStatus, isPersonalEmail, passwordFits, requestedLabel, shortDate, whenLabel,
} from "@/lib/adminUsers";
import type { AdminUserDetail, AdminUserLiteracy } from "@/types/admin.types";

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

// D-036: the design's AI literacy figure is the literacy test out of 100,
// shown only once final.
describe("aiLiteracy", () => {
  const base: AdminUserLiteracy = { status: "not_taken", score: null, max_score: null, percent: null, submitted_at: null };
  const cases: { name: string; l: AdminUserLiteracy | null; want: { value: string | null; note: string | null } }[] = [
    { name: "no test for the role", l: null, want: { value: null, note: "Not taken yet" } },
    { name: "not taken", l: base, want: { value: null, note: "Not taken yet" } },
    { name: "in progress", l: { ...base, status: "in_progress" }, want: { value: null, note: "In progress" } },
    { name: "grading", l: { ...base, status: "grading" }, want: { value: null, note: "Waiting for essay grading" } },
    { name: "final", l: { ...base, status: "final", score: 15, max_score: 20, percent: 75 }, want: { value: "75", note: null } },
    { name: "final, rounded", l: { ...base, status: "final", score: 2, max_score: 3, percent: 66.7 }, want: { value: "67", note: null } },
    { name: "final, zero is a score", l: { ...base, status: "final", score: 0, max_score: 20, percent: 0 }, want: { value: "0", note: null } },
  ];
  for (const c of cases) it(c.name, () => expect(aiLiteracy(c.l)).toEqual(c.want));
});

// D-036: the design's status pill; a pending password change is a status here.
describe("detailStatus", () => {
  const cases: { name: string; u: Pick<AdminUserDetail, "status" | "must_change_password">; want: string }[] = [
    { name: "active", u: { status: "active", must_change_password: false }, want: "Active" },
    { name: "must reset", u: { status: "active", must_change_password: true }, want: "Must reset password" },
    { name: "suspended", u: { status: "suspended", must_change_password: true }, want: "Suspended" },
    { name: "pending", u: { status: "pending", must_change_password: false }, want: "Pending approval" },
    { name: "rejected", u: { status: "rejected", must_change_password: false }, want: "Rejected" },
  ];
  for (const c of cases) it(c.name, () => expect(detailStatus(c.u).label).toBe(c.want));
});

describe("shortDate and createdLine", () => {
  const now = new Date("2026-12-17T08:00:00Z");
  const dates = [
    { name: "this year has no year", iso: "2026-09-03T03:00:00Z", want: "3 Sep" },
    { name: "an earlier year keeps it", iso: "2025-09-03T03:00:00Z", want: "3 Sep 2025" },
    // 31 Dec 18:00 UTC is already 1 Jan in WIB, and so in this year.
    { name: "the day and the year are WIB's", iso: "2025-12-31T18:00:00Z", want: "1 Jan" },
    { name: "every month has its fixed name", iso: "2026-06-15T03:00:00Z", want: "15 Jun" },
  ];
  for (const c of dates) it(c.name, () => expect(shortDate(c.iso, now)).toBe(c.want));

  const user = (over: Partial<AdminUserDetail>) => ({
    status: "active", created_at: "2026-09-01T03:00:00Z", status_changed_at: null, status_changed_by_name: null, ...over,
  }) as AdminUserDetail;
  const year = new Date().getFullYear();
  const lines = [
    { name: "approved by an admin", u: user({ status_changed_at: `${year}-09-03T03:00:00Z`, status_changed_by_name: "Ratna Dewi" }), want: "Approved by Ratna Dewi, 3 Sep" },
    { name: "suspended uses its own verb", u: user({ status: "suspended", status_changed_at: `${year}-09-03T03:00:00Z`, status_changed_by_name: "Ratna Dewi" }), want: "Suspended by Ratna Dewi, 3 Sep" },
    { name: "no record: the created day", u: user({ created_at: `${year}-09-01T03:00:00Z` }), want: "1 Sep" },
    { name: "admin unreadable: the created day", u: user({ created_at: `${year}-09-01T03:00:00Z`, status_changed_at: `${year}-09-03T03:00:00Z` }), want: "1 Sep" },
  ];
  for (const c of lines) it(c.name, () => expect(createdLine(c.u)).toBe(c.want));
});


// Days in Asia/Jakarta: 2026-12-11 10:00 WIB is 03:00 UTC.
describe("whenLabel and requestedLabel", () => {
  const now = new Date("2026-12-11T03:00:00Z");
  const cases = [
    { name: "today", iso: "2026-12-11T02:14:00Z", when: "Today, 09:14", requested: "Requested today, 09:14" },
    { name: "today early in WIB, yesterday in UTC", iso: "2026-12-10T18:30:00Z", when: "Today, 01:30", requested: "Requested today, 01:30" },
    { name: "yesterday", iso: "2026-12-10T05:00:00Z", when: "Yesterday", requested: "Requested yesterday" },
    { name: "earlier", iso: "2026-12-07T05:00:00Z", when: "Mon 7 Dec", requested: "Requested Mon 7 Dec" },
    // en-GB on newer ICU (CI's Linux) says "Sept": the name is spelled by us.
    { name: "September is Sep everywhere", iso: "2026-09-03T05:00:00Z", when: "Thu 3 Sep", requested: "Requested Thu 3 Sep" },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(whenLabel(c.iso, now)).toBe(c.when);
      expect(requestedLabel(c.iso, now)).toBe(c.requested);
    });
  }
});
