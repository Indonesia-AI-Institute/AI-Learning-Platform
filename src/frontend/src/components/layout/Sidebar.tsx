"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { navItemsFor } from "@/components/layout/navItems";
import { cn } from "@/lib/utils";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { adminService } from "@/services/admin.service";

// One shell for every role; only the menu items change. 220px wide, 60px
// collapsed. The current location gets the tint background, never only a
// color change.
export function Sidebar() {
  const pathname = usePathname();
  const { user } = useCurrentUser();
  const [collapsed, setCollapsed] = useState(false);

  const navItems = navItemsFor(user?.role, { literacyGate: user?.literacy_test_required === true });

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
          "flex h-16 shrink-0 items-center gap-2",
          collapsed ? "justify-center px-2" : "px-[18px]"
        )}
      >
        <BrandMark />
        {!collapsed && (
          <span className="truncate font-display text-[15px] font-bold tracking-[-0.01em] text-foreground">
            AI Learning
          </span>
        )}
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

      <div className={cn("pb-3", collapsed ? "px-2" : "px-3")}>
        <button
          type="button"
          onClick={() => setCollapsed(!collapsed)}
          aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
          aria-expanded={!collapsed}
          title={collapsed ? "Expand sidebar" : undefined}
          className={cn(
            "flex w-full items-center gap-2 rounded-md border border-dashed border-input px-2 py-1.5 text-xs font-semibold text-muted-foreground transition-colors hover:bg-background hover:text-foreground",
            collapsed && "justify-center"
          )}
        >
          {collapsed ? <ChevronRight className="size-4" /> : <ChevronLeft className="size-4" />}
          {!collapsed && <span>Collapse sidebar</span>}
        </button>
      </div>

      {user && (
        <div
          className={cn(
            "flex items-center gap-2 border-t border-sidebar-border py-3.5",
            collapsed ? "justify-center" : "px-[18px]"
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

// The product mark of the designs: two speech bubbles on the brand square.
function BrandMark() {
  return (
    <svg width="32" height="32" viewBox="0 0 36 36" fill="none" aria-hidden="true" className="shrink-0">
      <rect width="36" height="36" rx="9" className="fill-primary" />
      <path
        d="M9 11.5C9 10.67 9.67 10 10.5 10H20.5C21.33 10 22 10.67 22 11.5V17.5C22 18.33 21.33 19 20.5 19H15L11.5 22V19H10.5C9.67 19 9 18.33 9 17.5V11.5Z"
        fill="#FFFFFF"
      />
      <path
        d="M24 15H25.5C26.33 15 27 15.67 27 16.5V22.5C27 23.33 26.33 24 25.5 24H24.5V27L21 24H16.5C15.67 24 15 23.33 15 22.5V21.5"
        stroke="#FFFFFF"
        strokeWidth="1.8"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}
