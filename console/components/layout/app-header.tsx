"use client"

import * as React from "react"
import Link from "next/link"
import { ChevronRight, Menu, Search } from "lucide-react"

import { BreadcrumbDropdown } from "@/components/layout/breadcrumb-dropdown"
import { UserMenu } from "@/components/layout/user-menu"
import { ThemeToggle } from "@/components/theme-toggle"
import { Button } from "@/components/ui/button"
import { GoPloyLockup } from "@/components/ui/goploy-lockup"
import { GoPloyLogo } from "@/components/ui/goploy-logo"
import { siteConfig } from "@/config/site"
import { openCommandPalette } from "@/hooks/use-command-palette"
import type { BreadcrumbItem } from "@/lib/breadcrumbs"
import { cn } from "@/lib/utils"

interface AppHeaderProps {
  breadcrumbs: BreadcrumbItem[]
  isCollapsed: boolean
  onToggleSidebar: () => void
}

/**
 * The global bar across the top of every console page: navigation toggle,
 * logo and breadcrumbs on the left, search and the account on the right.
 */
export function AppHeader({
  breadcrumbs,
  isCollapsed,
  onToggleSidebar,
}: AppHeaderProps) {
  return (
    <header className="z-20 flex h-12 shrink-0 items-center justify-between gap-3 border-b border-border bg-card px-2 sm:px-3">
      <div className="flex min-w-0 items-center gap-1.5">
        <Button
          type="button"
          size="icon-sm"
          variant="ghost"
          className="hidden text-muted-foreground hover:text-foreground lg:flex"
          onClick={onToggleSidebar}
          aria-expanded={!isCollapsed}
          aria-controls="console-navigation"
          aria-label={isCollapsed ? "Expand navigation" : "Collapse navigation"}
          title={isCollapsed ? "Expand navigation" : "Collapse navigation"}
        >
          <Menu className="size-4" />
        </Button>

        <Link
          href="/dashboard"
          className="flex shrink-0 items-center rounded-sm px-1.5 py-1 hover:bg-muted"
          title={`${siteConfig.name} home`}
        >
          <GoPloyLogo className="size-6 sm:hidden" title={siteConfig.name} />
          <GoPloyLockup height={22} className="max-sm:hidden" />
        </Link>

        <span aria-hidden="true" className="mx-1.5 h-5 w-px bg-border max-sm:hidden" />

        <nav
          aria-label="Breadcrumbs"
          className="flex min-w-0 items-center gap-1 text-[13px] text-muted-foreground"
        >
          {breadcrumbs.map((crumb, i) => (
            <React.Fragment key={crumb.href}>
              {i > 0 && (
                <ChevronRight
                  aria-hidden="true"
                  className={cn(
                    "size-3.5 shrink-0 text-muted-foreground/70",
                    !crumb.isCurrent && "max-sm:hidden"
                  )}
                />
              )}
              {crumb.dropdownItems && crumb.dropdownItems.length > 0 ? (
                <BreadcrumbDropdown
                  className={cn(!crumb.isCurrent && "max-sm:hidden")}
                  label={crumb.label}
                  href={crumb.href}
                  isCurrent={crumb.isCurrent}
                  items={crumb.dropdownItems}
                />
              ) : crumb.isCurrent ? (
                <span
                  aria-current="page"
                  className="min-w-0 truncate font-semibold text-foreground sm:max-w-[260px]"
                >
                  {crumb.label}
                </span>
              ) : (
                <Link
                  href={crumb.href}
                  className="max-w-[150px] shrink-0 truncate transition-colors hover:text-[var(--tk-link)] hover:underline max-sm:hidden"
                >
                  {crumb.label}
                </Link>
              )}
            </React.Fragment>
          ))}
        </nav>
      </div>

      <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
        <button
          type="button"
          onClick={openCommandPalette}
          title="Search the console (⌘K)"
          aria-label="Search the console"
          aria-keyshortcuts="Meta+K Control+K"
          className="flex h-11 min-w-11 items-center justify-center gap-2 rounded-sm text-[13px] text-muted-foreground transition-colors hover:text-foreground sm:h-8 sm:w-56 sm:justify-start sm:border sm:border-border sm:bg-[var(--tk-surface)] sm:px-2.5 md:w-72"
        >
          <Search className="size-4 shrink-0" />
          <span className="hidden truncate sm:inline">
            Find projects, services, nodes
          </span>
          <kbd className="ml-auto hidden h-5 items-center border border-border bg-card px-1.5 font-mono text-xs text-muted-foreground md:inline-flex">
            ⌘K
          </kbd>
        </button>

        <ThemeToggle />
        <UserMenu />
      </div>
    </header>
  )
}
