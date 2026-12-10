import { describe, it, expect } from "bun:test";
import { isAdmin, managesClasses } from "@/lib/roles";

type Who = { role: "student" | "teacher" | "admin" } | null | undefined;

// Teachers and admins get the teacher view; only admins are admins.
describe("roles", () => {
  const cases: { name: string; user: Who; manages: boolean; admin: boolean }[] = [
    { name: "teacher", user: { role: "teacher" }, manages: true, admin: false },
    { name: "admin", user: { role: "admin" }, manages: true, admin: true },
    { name: "student", user: { role: "student" }, manages: false, admin: false },
    { name: "signed out (undefined)", user: undefined, manages: false, admin: false },
    { name: "signed out (null)", user: null, manages: false, admin: false },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(managesClasses(c.user)).toBe(c.manages);
      expect(isAdmin(c.user ?? undefined)).toBe(c.admin);
    });
  }
});
