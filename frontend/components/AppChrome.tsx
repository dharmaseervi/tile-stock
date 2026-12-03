"use client";

import { usePathname } from "next/navigation";
import { SidebarInset, SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar";
import AppSidebar from "@/components/AppSidebar";

/** Pages that are reachable without signing in, or that deliberately stand
 *  on their own: the marketing page, the auth screens, onboarding, and the
 *  public price list a customer opens from a WhatsApp message. */
const BARE = [
  "/", "/login", "/signup", "/setup", "/privacy",
  "/forgot-password", "/reset-password", "/accept-invite", "/price-list",
];

function isBare(pathname: string) {
  return BARE.some((p) => pathname === p || (p !== "/" && pathname.startsWith(p + "/")));
}

/** Wraps the signed-in part of the app in the sidebar shell. Sits in the
 *  root layout so pages don't each have to mount their own navigation. */
export default function AppChrome({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  if (isBare(pathname)) return <>{children}</>;

  return (
    <SidebarProvider>
      <AppSidebar />
      <SidebarInset className="min-w-0">
        {/* Phones get a slim bar: the sidebar itself is a drawer there. */}
        <header
          className="sticky top-0 z-20 flex h-12 items-center gap-2 border-b bg-white px-3 print:hidden"
          style={{ borderColor: "var(--color-grout)" }}
        >
          <SidebarTrigger />
          <span
            className="font-[family-name:var(--font-display)] text-[15px] italic md:hidden"
            style={{ color: "var(--color-glaze-deep)" }}
          >
            Tiles Stock
          </span>
        </header>
        {children}
      </SidebarInset>
    </SidebarProvider>
  );
}
