"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  LayoutDashboard, Package, ArrowLeftRight, LogOut, FileText, Users,
  BarChart2, RefreshCw, Settings, Activity, ScanLine, Store,
} from "lucide-react";
import { api, signOut, type OrgProfile } from "@/lib/api";
import LogoMark from "@/components/LogoMark";
import {
  Sidebar, SidebarContent, SidebarFooter, SidebarGroup, SidebarGroupContent,
  SidebarGroupLabel, SidebarHeader, SidebarMenu, SidebarMenuButton,
  SidebarMenuItem, SidebarRail, useSidebar,
} from "@/components/ui/sidebar";

const groups = [
  {
    label: "Shop floor",
    items: [
      { href: "/dashboard", label: "Dashboard", icon: LayoutDashboard },
      { href: "/products", label: "Products", icon: Package },
      { href: "/stock/move", label: "Stock in / out", icon: ArrowLeftRight },
      { href: "/scan", label: "Scan a label", icon: ScanLine },
    ],
  },
  {
    label: "Selling",
    items: [
      { href: "/orders", label: "Challans", icon: FileText },
      { href: "/customers", label: "Customers", icon: Users },
      { href: "/reorder", label: "Reorder", icon: RefreshCw },
    ],
  },
  {
    label: "Records",
    items: [
      { href: "/analytics", label: "Analytics", icon: BarChart2 },
      { href: "/activity", label: "Activity", icon: Activity },
      { href: "/settings", label: "Settings", icon: Settings },
    ],
  },
];

export default function AppSidebar() {
  const router = useRouter();
  const pathname = usePathname();
  const { setOpenMobile, isMobile } = useSidebar();
  const [org, setOrg] = useState<OrgProfile | null>(null);

  // Every signed-in page renders the sidebar, so this is the one place that
  // sends a shop which hasn't finished onboarding to /setup.
  useEffect(() => {
    api.getOrg()
      .then((o) => {
        setOrg(o);
        if (!o.setup_complete) router.replace("/setup");
      })
      .catch(() => {});
  }, []);

  async function logout() {
    await signOut();
    router.push("/login");
  }

  // Tapping a link on a phone should close the drawer behind it.
  const close = () => { if (isMobile) setOpenMobile(false); };

  // Printing is handled by a @media print rule in globals.css rather than a
  // class here: the component renders a spacer div outside the one a
  // className reaches, and that spacer would still reserve the width.
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader className="border-b border-sidebar-border">
        <div className="flex items-center gap-2 px-2 py-1.5 group-data-[collapsible=icon]:px-0 group-data-[collapsible=icon]:justify-center">
          <span className="shrink-0" style={{ color: "var(--color-glaze-deep)" }}>
            <LogoMark size={18} />
          </span>
          <span className="min-w-0 group-data-[collapsible=icon]:hidden">
            <span
              className="block truncate font-[family-name:var(--font-display)] text-[15px] italic leading-tight"
              style={{ color: "var(--color-glaze-deep)" }}
            >
              Tiles Stock
            </span>
            {org?.name && (
              <span className="block truncate text-[11px]" style={{ color: "var(--color-ink-soft)" }}>
                {org.name}
              </span>
            )}
          </span>
        </div>
      </SidebarHeader>

      <SidebarContent>
        {groups.map((group) => (
          <SidebarGroup key={group.label}>
            <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {group.items.map((item) => {
                  const active =
                    pathname === item.href || pathname.startsWith(item.href + "/");
                  const Icon = item.icon;
                  return (
                    <SidebarMenuItem key={item.href}>
                      <SidebarMenuButton
                        isActive={active}
                        tooltip={item.label}
                        render={
                          <Link href={item.href} onClick={close}>
                            <Icon />
                            <span>{item.label}</span>
                          </Link>
                        }
                      />
                    </SidebarMenuItem>
                  );
                })}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        ))}
      </SidebarContent>

      <SidebarFooter className="border-t border-sidebar-border">
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              tooltip="Shop details"
              render={
                <Link href="/setup" onClick={close}>
                  <Store />
                  <span>Shop details</span>
                </Link>
              }
            />
          </SidebarMenuItem>
          <SidebarMenuItem>
            <SidebarMenuButton tooltip="Log out" onClick={logout}>
              <LogOut />
              <span>Log out</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>

      <SidebarRail />
    </Sidebar>
  );
}
