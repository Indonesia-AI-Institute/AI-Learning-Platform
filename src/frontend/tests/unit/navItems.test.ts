import { describe, it, expect } from "bun:test";
import { navItemsFor } from "@/components/layout/navItems";

type Role = "student" | "teacher" | "admin" | undefined;

describe("navItemsFor", () => {
  // D-001: there are no courses. D-025 Q-1: the teacher menu is the
  // designs' (tasks live in each class; /tasks and /analytics stay
  // reachable by URL only). D-020 Q-3:
  // the student menu is Dashboard and My classes; a student held at the
  // literacy test sees only the test (PRD p.21–22). The student menu shows
  // until the user is known.
  const cases: { name: string; role: Role; gate?: boolean; labels: string[]; hrefs?: string[] }[] = [
    {
      name: "admin (PRD p.16, D-021)",
      role: "admin",
      labels: ["Dashboard", "Users", "Tutor agents", "Literacy test", "Classes", "Settings"],
      hrefs: ["/dashboard", "/admin/users", "/admin/agents", "/literacy/results", "/admin/classes", "/admin/settings"],
    },
    { name: "admin is never gated", role: "admin", gate: true, labels: ["Dashboard", "Users", "Tutor agents", "Literacy test", "Classes", "Settings"] },
    {
      name: "teacher",
      role: "teacher",
      labels: ["Dashboard", "Tutor agents", "Literacy test", "Classes"],
      hrefs: ["/dashboard", "/agents", "/literacy/results", "/classes"],
    },
    { name: "teacher is never gated", role: "teacher", gate: true, labels: ["Dashboard", "Tutor agents", "Literacy test", "Classes"] },
    { name: "student", role: "student", labels: ["Dashboard", "My classes"], hrefs: ["/dashboard", "/classes"] },
    { name: "student at the literacy gate", role: "student", gate: true, labels: ["Literacy test"], hrefs: ["/literacy-test"] },
    { name: "unknown user", role: undefined, labels: ["Dashboard", "My classes"] },
  ];
  for (const c of cases) {
    it(c.name, () => {
      const items = navItemsFor(c.role, { literacyGate: c.gate });
      expect(items.some((i) => /course/i.test(i.label) || i.href.includes("course"))).toBe(false);
      expect(items.map((i) => i.label)).toEqual(c.labels);
      if (c.hrefs) expect(items.map((i) => i.href)).toEqual(c.hrefs);
    });
  }
});
