import {
  BarChart2, BookOpenCheck, Bot, ClipboardList, LayoutDashboard, Settings, UserCog, Users, type LucideIcon,
} from "lucide-react";

export interface NavItem {
  label: string;
  href: string;
  icon: LucideIcon;
}

// D-020 Q-3: the design's menu. Tasks, Chat and Analytics stay reachable by
// URL until WP-9 replaces them with the class page tabs.
const STUDENT_NAV: NavItem[] = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "My classes", href: "/classes", icon: Users },
];

// A student held at the literacy test sees only the test (PRD p.21–22);
// Sign out stays in the top bar.
const LITERACY_GATE_NAV: NavItem[] = [
  { label: "Literacy test", href: "/literacy-test", icon: BookOpenCheck },
];

// PRD p.16 and D-021: the admin sidebar of the designs. Tasks live in each
// class (D-008); Analytics stays reachable by URL until WP-6/WP-8.
const ADMIN_NAV: NavItem[] = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "Users", href: "/admin/users", icon: UserCog },
  { label: "Tutor agents", href: "/admin/agents", icon: Bot },
  { label: "Literacy test", href: "/literacy/results", icon: BookOpenCheck },
  { label: "Classes", href: "/admin/classes", icon: Users },
  { label: "Settings", href: "/admin/settings", icon: Settings },
];

// D-014 Q-1: the design's order; Tasks and Analytics stay until WP-8
// replaces them, and Tutor agents comes with T-15.
const TEACHER_NAV: NavItem[] = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "Literacy test", href: "/literacy/results", icon: BookOpenCheck },
  { label: "Classes", href: "/classes", icon: Users },
  { label: "Tasks", href: "/tasks", icon: ClipboardList },
  { label: "Analytics", href: "/analytics", icon: BarChart2 },
];

/** The sidebar's menu for a role; the student menu until the user loads.
 *  Kept apart from Sidebar.tsx so it can be tested without rendering it:
 *  several integration tests stub the Sidebar module, and on Linux that
 *  stub leaked into a render test of the real one (CI, PR #13). */
export function navItemsFor(role: string | undefined, opts: { literacyGate?: boolean } = {}): NavItem[] {
  if (role === "admin") return ADMIN_NAV;
  if (role === "teacher") return TEACHER_NAV;
  return opts.literacyGate ? LITERACY_GATE_NAV : STUDENT_NAV;
}
