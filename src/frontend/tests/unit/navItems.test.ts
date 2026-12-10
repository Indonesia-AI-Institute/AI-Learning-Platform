import { describe, it, expect } from "bun:test";
import { navItemsFor } from "@/components/layout/navItems";

type Role = "student" | "teacher" | "admin" | undefined;

describe("navItemsFor", () => {
  // D-001: there are no courses. D-014 Q-1: the teacher menu follows the
  // design's order, with Tasks and Analytics kept until WP-8. Each role
  // goes to its own classes page; the student menu shows until the user
  // is known.
  const cases: { name: string; role: Role; classes: [string, string]; literacy?: string; labels?: string[] }[] = [
    { name: "admin", role: "admin", classes: ["Classes", "/admin/classes"] },
    {
      name: "teacher",
      role: "teacher",
      classes: ["Classes", "/classes"],
      literacy: "/literacy/results",
      labels: ["Dashboard", "Literacy test", "Classes", "Tasks", "Analytics"],
    },
    { name: "student", role: "student", classes: ["My Classes", "/classes"] },
    { name: "unknown user", role: undefined, classes: ["My Classes", "/classes"] },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const items = navItemsFor(c.role);
      expect(items.map((i) => i.label)).toContain("Dashboard");
      expect(items.some((i) => /course/i.test(i.label) || i.href.includes("course"))).toBe(false);
      expect(items.find((i) => i.label === c.classes[0])?.href).toBe(c.classes[1]);
      expect(items.find((i) => i.label === "Literacy test")?.href).toBe(c.literacy);
      if (c.labels) expect(items.map((i) => i.label)).toEqual(c.labels);
      if (c.role === undefined) expect(items).toEqual(navItemsFor("student"));
    });
  }
});
