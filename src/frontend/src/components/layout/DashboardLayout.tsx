"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { Sidebar } from "@/components/layout/Sidebar";
import { Navbar } from "@/components/layout/Navbar";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { LITERACY_TEST_PATH } from "@/lib/errors";
import { mustTakeLiteracyTest } from "@/lib/literacyTest";

interface DashboardLayoutProps {
  children: React.ReactNode;
  title?: string;
}

// A student held at the literacy test may open only the test (PRD p.21–22:
// "Any other page redirects to the literacy test page"). The API refuses
// their other calls anyway (G-2); this keeps the page from showing first.
// The path is read from window, not usePathname: several tests mock
// next/navigation with useRouter alone.
export function DashboardLayout({ children, title }: DashboardLayoutProps) {
  const router = useRouter();
  const { user } = useCurrentUser();
  const redirect = mustTakeLiteracyTest(user, typeof window === "undefined" ? null : window.location.pathname);

  useEffect(() => {
    if (redirect) router.replace(LITERACY_TEST_PATH);
  }, [redirect, router]);

  return (
    <div className="flex h-screen overflow-hidden bg-background">
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <Navbar title={title} />
        <main className="flex-1 overflow-y-auto px-8 py-7">
          {redirect ? null : children}
        </main>
      </div>
    </div>
  );
}
