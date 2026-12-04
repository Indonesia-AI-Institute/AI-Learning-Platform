"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  LayoutDashboard, BookOpen, Users, MessageSquare,
  BarChart2, ClipboardList, GraduationCap, ChevronLeft, ChevronRight, UserCog, Bot,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { adminService } from "@/services/admin.service";

const STUDENT_NAV = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "Courses", href: "/courses", icon: BookOpen },
  { label: "My Classes", href: "/classes", icon: Users },
  { label: "Tasks", href: "/tasks", icon: ClipboardList },
  { label: "Chat", href: "/chat/sessions", icon: MessageSquare },
  { label: "Analytics", href: "/analytics/me", icon: BarChart2 },
];

const ADMIN_NAV = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "Users", href: "/admin/users", icon: UserCog },
  { label: "Tutor agents", href: "/admin/agents", icon: Bot },
  { label: "Courses", href: "/courses", icon: BookOpen },
  { label: "Classes", href: "/classes", icon: Users },
  { label: "Tasks", href: "/tasks", icon: ClipboardList },
  { label: "Analytics", href: "/analytics", icon: BarChart2 },
];

const TEACHER_NAV = [
  { label: "Dashboard", href: "/dashboard", icon: LayoutDashboard },
  { label: "Courses", href: "/courses", icon: BookOpen },
  { label: "Classes", href: "/classes", icon: Users },
  { label: "Tasks", href: "/tasks", icon: ClipboardList },
  { label: "Analytics", href: "/analytics", icon: BarChart2 },
];

// One shell for every role; only the menu items change. 220px wide, 60px
// collapsed. The current location gets the tint background, never only a
// color change.
export function Sidebar() {
  const pathname = usePathname();
  const { user } = useCurrentUser();
  const [collapsed, setCollapsed] = useState(false);

  const navItems =
    user?.role === "admin" ? ADMIN_NAV : user?.role === "teacher" ? TEACHER_NAV : STUDENT_NAV;

  // Requests waiting on an admin are shown next to Users.
  const { data: summary } = useQuery({
    queryKey: ["adminSummary"],
    queryFn: adminService.getSummary,
    enabled: user?.role === "admin",
  });
  const waiting = summary?.pending ?? 0;

  return (
    <aside
      className={cn(
        "sticky top-0 flex h-screen shrink-0 flex-col border-r border-border bg-sidebar transition-[width] duration-200",
        collapsed ? "w-[60px]" : "w-[220px]"
      )}
    >
      <div
        className={cn(
          "flex h-14 shrink-0 items-center",
          collapsed ? "justify-center px-2" : "justify-between pr-2 pl-4"
        )}
      >
        {!collapsed && (
          <div className="flex min-w-0 items-center gap-2">
            <GraduationCap className="size-4 shrink-0 text-primary" />
            <span className="truncate font-display text-[15px] font-bold tracking-[-0.01em] text-primary">
              AI Learning
            </span>
          </div>
        )}
        <Button
          variant="ghost"
          size="icon-sm"
          onClick={() => setCollapsed(!collapsed)}
          aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
          aria-expanded={!collapsed}
        >
          {collapsed ? <ChevronRight /> : <ChevronLeft />}
        </Button>
      </div>

      <nav
        aria-label="Main"
        className={cn(
          "flex flex-1 flex-col gap-1 overflow-x-hidden overflow-y-auto py-2",
          collapsed ? "px-2" : "px-3"
        )}
      >
        {navItems.map((item) => {
          const Icon = item.icon;
          const isActive =
            item.href === "/dashboard"
              ? pathname === item.href
              : pathname.startsWith(item.href);

          return (
            <Link
              key={item.href}
              href={item.href}
              aria-current={isActive ? "page" : undefined}
              title={collapsed ? item.label : undefined}
              className={cn(
                "flex items-center gap-2 rounded-md p-2 text-sm transition-colors",
                collapsed && "justify-center",
                isActive
                  ? "bg-sidebar-accent font-semibold text-sidebar-accent-foreground"
                  : "font-medium text-sidebar-foreground hover:bg-background hover:text-foreground"
              )}
            >
              <Icon className="size-4 shrink-0" />
              <span className={cn("flex-1 truncate", collapsed && "sr-only")}>
                {item.label}
              </span>
              {item.href === "/admin/users" && waiting > 0 && (
                <span
                  className={cn(
                    "rounded-full bg-primary px-1.5 text-2xs leading-[18px] font-semibold text-primary-foreground tabular-nums",
                    collapsed && "sr-only"
                  )}
                >
                  {waiting}
                  <span className="sr-only"> waiting for approval</span>
                </span>
              )}
            </Link>
          );
        })}
      </nav>

      {user && (
        <div
          className={cn(
            "mb-3 flex items-center gap-2 border-t border-sidebar-border pt-2.5",
            collapsed ? "mx-2 justify-center" : "mx-3 px-1.5"
          )}
          title={collapsed ? `${user.full_name} (${user.role})` : undefined}
        >
          <div
            aria-hidden="true"
            className="flex size-[30px] shrink-0 items-center justify-center rounded-full bg-primary font-bold text-primary-foreground"
          >
            {user.full_name.charAt(0).toUpperCase()}
          </div>
          <div className={cn("min-w-0", collapsed && "sr-only")}>
            <p className="truncate font-semibold">{user.full_name}</p>
            <p className="text-2xs text-muted-foreground capitalize">{user.role}</p>
          </div>
        </div>
      )}
    </aside>
  );
}
