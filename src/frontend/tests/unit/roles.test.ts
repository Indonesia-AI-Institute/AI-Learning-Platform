import { describe, it, expect } from "bun:test";
import { isAdmin, managesCourses } from "@/lib/roles";

describe("managesCourses", () => {
  it("gives teachers and admins the teacher view", () => {
    expect(managesCourses({ role: "teacher" })).toBe(true);
    expect(managesCourses({ role: "admin" })).toBe(true);
  });

  it("keeps students and signed-out visitors out of it", () => {
    expect(managesCourses({ role: "student" })).toBe(false);
    expect(managesCourses(undefined)).toBe(false);
    expect(managesCourses(null)).toBe(false);
  });
});

describe("isAdmin", () => {
  it("is true for admins only", () => {
    expect(isAdmin({ role: "admin" })).toBe(true);
    expect(isAdmin({ role: "teacher" })).toBe(false);
    expect(isAdmin(undefined)).toBe(false);
  });
});
