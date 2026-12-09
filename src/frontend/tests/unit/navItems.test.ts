import { describe, it, expect } from "bun:test";
import { navItemsFor } from "@/components/layout/navItems";

// D-001: there are no courses, so no role's menu offers them.
describe("navItemsFor", () => {
  it("has no Courses item for any role", () => {
    for (const role of ["student", "teacher", "admin", undefined]) {
      const items = navItemsFor(role);
      expect(items.map((i) => i.label)).toContain("Dashboard");
      expect(items.some((i) => /course/i.test(i.label) || i.href.includes("course"))).toBe(false);
    }
  });

  it("sends each role to its own classes page", () => {
    expect(navItemsFor("admin").find((i) => i.label === "Classes")?.href).toBe("/admin/classes");
    expect(navItemsFor("teacher").find((i) => i.label === "Classes")?.href).toBe("/classes");
    expect(navItemsFor("student").find((i) => i.label === "My Classes")?.href).toBe("/classes");
  });

  it("shows the student menu until the user is known", () => {
    expect(navItemsFor(undefined)).toEqual(navItemsFor("student"));
  });
});
