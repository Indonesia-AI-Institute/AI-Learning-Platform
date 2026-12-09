import {
  BarChart2, Bot, ClipboardList, LayoutDashboard, MessageSquare, UserCog, Users, type LucideIcon,
} from "lucide-react";

export interface NavItem {
  label: string;
  href: string;
  icon: LucideIcon;
}

const STUDENT_NAV: NavItem[] = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "My Classes", href: "/classes", icon: Users },
  { label: "Tasks", href: "/tasks", icon: ClipboardList },
  { label: "Chat", href: "/chat/sessions", icon: MessageSquare },
  { label: "Analytics", href: "/analytics/me", icon: BarChart2 },
];

const ADMIN_NAV: NavItem[] = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "Users", href: "/admin/users", icon: UserCog },
  { label: "Tutor agents", href: "/admin/agents", icon: Bot },
  { label: "Classes", href: "/admin/classes", icon: Users },
  { label: "Tasks", href: "/tasks", icon: ClipboardList },
  { label: "Analytics", href: "/analytics", icon: BarChart2 },
];

const TEACHER_NAV: NavItem[] = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "Classes", href: "/classes", icon: Users },
  { label: "Tasks", href: "/tasks", icon: ClipboardList },
  { label: "Analytics", href: "/analytics", icon: BarChart2 },
];

/** The sidebar's menu for a role; the student menu until the user loads.
 *  Kept apart from Sidebar.tsx so it can be tested without rendering it:
 *  several integration tests stub the Sidebar module, and on Linux that
 *  stub leaked into a render test of the real one (CI, PR #13). */
export function navItemsFor(role: string | undefined): NavItem[] {
  return role === "admin" ? ADMIN_NAV : role === "teacher" ? TEACHER_NAV : STUDENT_NAV;
}
