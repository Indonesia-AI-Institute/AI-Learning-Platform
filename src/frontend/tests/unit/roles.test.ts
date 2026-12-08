import { describe, it, expect } from "bun:test";
import { isAdmin, managesClasses } from "@/lib/roles";

describe("managesClasses", () => {
  it("gives teachers and admins the teacher view", () => {
    expect(managesClasses({ role: "teacher" })).toBe(true);
    expect(managesClasses({ role: "admin" })).toBe(true);
  });

  it("keeps students and signed-out visitors out of it", () => {
    expect(managesClasses({ role: "student" })).toBe(false);
    expect(managesClasses(undefined)).toBe(false);
    expect(managesClasses(null)).toBe(false);
  });
});

describe("isAdmin", () => {
  it("is true for admins only", () => {
    expect(isAdmin({ role: "admin" })).toBe(true);
    expect(isAdmin({ role: "teacher" })).toBe(false);
    expect(isAdmin(undefined)).toBe(false);
  });
});
