"use client"

import { CalendarClock, Loader2 } from "lucide-react"

import { SettingsSectionHeader } from "@/components/settings/settings-section-header"
import { useAutoUpdate, useSetAutoUpdate } from "@/hooks/use-auto-update"
import { describeUtcHour } from "@/lib/auto-update"
import { cn } from "@/lib/utils"

const HOURS = Array.from({ length: 24 }, (_, h) => h)

/**
 * Daily automatic update: in the chosen hour the master installs a newer release on every node,
 * the same ordered update as the Update Platform button, and never while a deployment runs.
 */
export function AutoUpdateCard() {
  const { data, isLoading, isError } = useAutoUpdate()
  const save = useSetAutoUpdate()

  const enabled = data?.enabled ?? false
  const hour = data?.hour ?? 3
  const busy = isLoading || save.isPending || !data

  return (
    <div className="space-y-5 border border-border bg-card tk-enter p-5 sm:p-6">
      <SettingsSectionHeader
        icon={CalendarClock}
        title="Automatic updates"
        description="Install new GoPloy releases by themselves, once a day. Workers update one at a time and the master last; a snapshot is taken first."
        badge={
          data && (
            <span
              className={cn(
                "inline-flex items-center gap-1.5 rounded-sm px-1.5 py-0.5 text-xs font-semibold",
                enabled
                  ? "bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
                  : "bg-muted text-muted-foreground"
              )}
            >
              <span
                className={cn(
                  "size-1.5",
                  enabled ? "bg-emerald-500" : "bg-muted-foreground"
                )}
              />
              {enabled ? "On" : "Off"}
            </span>
          )
        }
      />

      {isError && (
        <p className="text-xs text-destructive">
          Could not load the automatic update settings.
        </p>
      )}

      <div className="flex items-start justify-between gap-4">
        <div className="space-y-1">
          <label
            htmlFor="auto-update-enabled"
            className="text-sm font-medium text-foreground"
          >
            Update automatically
          </label>
          <p className="text-xs text-muted-foreground">
            A running deployment is never interrupted: the update waits for it
            and tries again within the same hour.
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {save.isPending && (
            <Loader2 className="size-3.5 animate-spin text-muted-foreground" />
          )}
          <input
            id="auto-update-enabled"
            type="checkbox"
            role="switch"
            aria-checked={enabled}
            checked={enabled}
            disabled={busy}
            onChange={(e) => save.mutate({ enabled: e.target.checked, hour })}
            className="size-4 cursor-pointer accent-primary disabled:cursor-not-allowed"
          />
        </div>
      </div>

      <div className="flex flex-wrap items-center gap-2 text-xs">
        <label htmlFor="auto-update-hour" className="text-muted-foreground">
          Update window
        </label>
        <select
          id="auto-update-hour"
          value={hour}
          disabled={busy}
          onChange={(e) => save.mutate({ enabled, hour: Number(e.target.value) })}
          className="h-7 border border-border bg-background px-2 font-mono text-xs text-foreground disabled:opacity-60"
        >
          {HOURS.map((h) => (
            <option key={h} value={h}>
              {String(h).padStart(2, "0")}:00 UTC
            </option>
          ))}
        </select>
        <span className="text-muted-foreground">{describeUtcHour(hour)}</span>
      </div>

      {save.isError && (
        <p className="text-xs text-destructive">
          {save.error instanceof Error
            ? save.error.message
            : "Could not save the automatic update settings."}
        </p>
      )}

      {data?.lastAttemptAt && (
        <p className="border-t border-border pt-4 text-xs text-muted-foreground">
          Last check {new Date(data.lastAttemptAt).toLocaleString()}:{" "}
          <span className="text-foreground">{data.lastResult}</span>
        </p>
      )}
    </div>
  )
}
