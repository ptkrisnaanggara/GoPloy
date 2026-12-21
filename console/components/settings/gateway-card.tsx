"use client"

import * as React from "react"
import { Check, Copy, Loader2, Network } from "lucide-react"

import { SettingsSectionHeader } from "@/components/settings/settings-section-header"
import { useGatewayStatus, useSetGatewayEnabled } from "@/hooks/use-gateway"
import { copyToClipboard } from "@/lib/clipboard"
import { cn } from "@/lib/utils"

/**
 * The gateway: the master takes every service's domains and forwards each request over the
 * mesh to the nodes that run the service.
 */
export function GatewayCard() {
  const { data: status, isLoading, isError } = useGatewayStatus()
  const setEnabled = useSetGatewayEnabled()
  const [copied, setCopied] = React.useState(false)

  const enabled = status?.enabled ?? false
  const state = !status
    ? null
    : !status.enabled
      ? { label: "Off", tone: "muted" as const }
      : status.active
        ? { label: "Active", tone: "ok" as const }
        : { label: "Waiting", tone: "warn" as const }

  const handleCopy = async () => {
    if (!status?.address) return
    if (await copyToClipboard(status.address)) {
      setCopied(true)
      setTimeout(() => setCopied(false), 1500)
    }
  }

  return (
    <div className="space-y-5 border border-border bg-card tk-enter p-5 sm:p-6">
      <SettingsSectionHeader
        icon={Network}
        title="Gateway"
        description="Send every service domain to the master. Traefik on the master holds the certificates and forwards each request over the WireGuard mesh to the nodes that run the service."
        badge={
          state && (
            <span
              className={cn(
                "inline-flex items-center gap-1.5 rounded-sm px-1.5 py-0.5 text-xs font-semibold",
                state.tone === "ok" && "bg-emerald-500/10 text-emerald-700 dark:text-emerald-400",
                state.tone === "warn" && "bg-amber-500/10 text-amber-700 dark:text-amber-400",
                state.tone === "muted" && "bg-muted text-muted-foreground"
              )}
            >
              <span
                className={cn(
                  "size-1.5",
                  state.tone === "ok" && "bg-emerald-500",
                  state.tone === "warn" && "bg-amber-500",
                  state.tone === "muted" && "bg-muted-foreground"
                )}
              />
              {state.label}
            </span>
          )
        }
      />

      {isError && (
        <p className="text-xs text-destructive">
          Could not load the gateway status. Reload the page to try again.
        </p>
      )}

      <div className="flex items-start justify-between gap-4">
        <div className="space-y-1">
          <label
            htmlFor="gateway-enabled"
            className="text-sm font-medium text-foreground"
          >
            Route all domains through the master
          </label>
          <p className="text-xs text-muted-foreground">
            Other nodes keep only their own sslip.io names and no longer need
            ports 80 and 443 open. Databases and Compose stacks keep routing on
            their own node.
          </p>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {setEnabled.isPending && (
            <Loader2 className="size-3.5 animate-spin text-muted-foreground" />
          )}
          <input
            id="gateway-enabled"
            type="checkbox"
            role="switch"
            aria-checked={enabled}
            checked={enabled}
            disabled={isLoading || setEnabled.isPending || !status}
            onChange={(e) => setEnabled.mutate(e.target.checked)}
            className="size-4 cursor-pointer accent-primary disabled:cursor-not-allowed"
          />
        </div>
      </div>

      {setEnabled.isError && (
        <p className="text-xs text-destructive">
          {setEnabled.error instanceof Error
            ? setEnabled.error.message
            : "Could not change the gateway."}
        </p>
      )}

      {status?.enabled && !status.active && status.reason && (
        <p className="border-l-2 border-amber-500 pl-3 text-xs text-muted-foreground">
          Not routing yet: {status.reason}. Until then every node keeps
          serving its own domains.
        </p>
      )}

      {status?.enabled && (
        <div className="space-y-2 border-t border-border pt-4">
          <p className="text-xs text-muted-foreground">
            Point the A record of every service domain at the master
            {status.nodeName ? ` (${status.nodeName})` : ""}:
          </p>
          <div className="flex items-center gap-2">
            <code className="rounded-sm border border-border bg-muted px-2 py-1 font-mono text-xs font-semibold text-foreground">
              {status.address || "address not reported yet"}
            </code>
            {status.address && (
              <button
                type="button"
                onClick={handleCopy}
                className="text-muted-foreground hover:text-foreground"
                aria-label={copied ? "Copied the address" : "Copy the address"}
              >
                {copied ? (
                  <Check className="size-3.5 text-emerald-500" />
                ) : (
                  <Copy className="size-3.5" />
                )}
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
