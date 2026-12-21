"use client"

import Link from "next/link"
import { usePathname } from "next/navigation"
import { BookOpen, ExternalLink } from "lucide-react"

import { sidebarNavigationGroups } from "@/config/navigation"
import { isNavigationItemActive } from "@/lib/navigation"
import { cn } from "@/lib/utils"

interface AppSidebarProps {
  isCollapsed: boolean
  navBadges: Record<string, string | undefined>
}

/**
 * Grouped console navigation under the global header. The current page is
 * marked by a filled row, bold text and the blue icon, so it stays visible
 * when the rail is collapsed to icons.
 */
export function AppSidebar({ isCollapsed, navBadges }: AppSidebarProps) {
  const pathname = usePathname()

  return (
    <aside
      id="console-navigation"
      aria-label="Console navigation"
      className={cn(
        "hidden h-full shrink-0 flex-col border-r border-border bg-sidebar transition-[width] duration-180 ease-in-out select-none lg:flex",
        isCollapsed ? "w-14" : "w-60"
      )}
    >
      <nav className="flex-1 overflow-y-auto px-2 py-3">
        {sidebarNavigationGroups.map((group, groupIdx) => (
          <div
            key={group.title}
            className={cn(groupIdx > 0 && "mt-4 border-t border-border pt-3")}
          >
            {!isCollapsed && (
              <div className="tk-label px-2.5 pb-1.5 text-foreground">
                {group.title}
              </div>
            )}

            <ul className="space-y-0.5">
              {group.items.map((item) => {
                const active = isNavigationItemActive(pathname, item.href)
                const badge = navBadges[item.href]
                const Icon = item.icon
                return (
                  <li key={item.href}>
                    <Link
                      href={item.href}
                      aria-current={active ? "page" : undefined}
                      aria-label={isCollapsed ? item.name : undefined}
                      title={isCollapsed ? item.name : undefined}
                      className={cn(
                        "flex h-9 items-center gap-2.5 rounded-sm text-[13.5px] transition-colors duration-120",
                        isCollapsed ? "justify-center" : "px-2.5",
                        active
                          ? "bg-[var(--tk-goploy-tint)] font-semibold text-foreground"
                          : "text-foreground/85 hover:bg-muted hover:text-foreground"
                      )}
                    >
                      <Icon
                        className={cn(
                          "size-4 shrink-0",
                          active ? "text-[var(--tk-link)]" : "text-muted-foreground"
                        )}
                      />
                      {!isCollapsed && (
                        <span className="min-w-0 flex-1 truncate">{item.name}</span>
                      )}
                      {!isCollapsed && badge && (
                        <span className="rounded-full bg-[var(--tk-surface)] px-2 text-xs leading-5 font-medium text-muted-foreground tabular-nums">
                          {badge}
                        </span>
                      )}
                      {isCollapsed && badge && (
                        <span className="sr-only">({badge})</span>
                      )}
                    </Link>
                  </li>
                )
              })}
            </ul>
          </div>
        ))}
      </nav>

      <div className="shrink-0 border-t border-border p-2">
        <a
          href="https://github.com/ptkrisnaanggara/goploy/tree/main/docs"
          target="_blank"
          rel="noopener noreferrer"
          aria-label={isCollapsed ? "Documentation (opens in a new tab)" : undefined}
          title={isCollapsed ? "Documentation" : undefined}
          className={cn(
            "flex h-9 items-center gap-2.5 rounded-sm text-[13px] text-muted-foreground transition-colors hover:bg-muted hover:text-foreground",
            isCollapsed ? "justify-center" : "px-2.5"
          )}
        >
          <BookOpen className="size-4 shrink-0" />
          {!isCollapsed && (
            <>
              <span className="flex-1">Documentation</span>
              <ExternalLink className="size-3 text-muted-foreground/70" />
            </>
          )}
        </a>
      </div>
    </aside>
  )
}
