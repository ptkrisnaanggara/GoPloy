"use client"

import * as React from "react"
import { Rocket, Save, Server } from "lucide-react"

import { Button } from "@/components/ui/button"
import { useTriggerDeploy } from "@/hooks/use-deployments"
import { useNodes } from "@/hooks/use-nodes"
import {
  useServicePlacements,
  useUpdateServicePlacements,
} from "@/hooks/use-services"
import type { ProjectService } from "@/types/platform"

/**
 * The nodes a service runs on. The primary node always stays; every node listed gets the same
 * release and answers on the service's domains, so DNS or a load balancer in front can spread
 * traffic across them.
 */
export function ServicePlacements({ service }: { service: ProjectService }) {
  const placements = useServicePlacements(service.id)
  const nodes = useNodes()
  const update = useUpdateServicePlacements(service.id)
  const deploy = useTriggerDeploy(service.id)

  // null means "no unsaved edit": the selection then follows the server.
  const [draft, setDraft] = React.useState<string[] | null>(null)
  const [error, setError] = React.useState<string | null>(null)
  const [pendingDeploy, setPendingDeploy] = React.useState(false)

  const saved = React.useMemo(
    () => (placements.data?.nodes ?? []).map((n) => n.nodeId),
    [placements.data]
  )
  const primaryId =
    placements.data?.nodes.find((n) => n.primary)?.nodeId ??
    service.targetNodeId
  const selected = draft ?? saved
  const unsupported = placements.data?.unsupported
  const dirty =
    draft !== null &&
    (draft.length !== saved.length || draft.some((id) => !saved.includes(id)))

  const toggle = (id: string, on: boolean) => {
    setError(null)
    const base = draft ?? saved
    setDraft(on ? [...base, id] : base.filter((x) => x !== id))
  }

  const save = () => {
    if (!draft) return
    setError(null)
    update.mutate(draft, {
      onSuccess: (data) => {
        setDraft(null)
        setPendingDeploy((data.added?.length ?? 0) > 0)
      },
      onError: (e) =>
        setError(e instanceof Error ? e.message : "Could not save."),
    })
  }

  // The primary node first, then the rest by name.
  const allNodes = [...(nodes.data ?? [])].sort((x, y) =>
    x.id === primaryId
      ? -1
      : y.id === primaryId
        ? 1
        : x.name.localeCompare(y.name)
  )

  return (
    <div className="tk-enter space-y-4 border border-border bg-card p-5 sm:p-6">
      <div className="border-b border-border pb-4">
        <h2 className="text-sm font-semibold text-foreground">Nodes</h2>
        <p className="text-xs text-muted-foreground">
          Every selected node runs the same release and replica count and
          answers on this service&apos;s domains; a Git service is built on each
          of them. Point DNS or a load balancer at their addresses to spread
          traffic. Cron jobs and the terminal stay on the primary node.
        </p>
      </div>

      {placements.isLoading || nodes.isLoading ? (
        <p className="text-xs text-muted-foreground">Loading nodes…</p>
      ) : placements.isError || nodes.isError ? (
        <p role="alert" className="text-xs text-destructive">
          Could not load the nodes of this service.
        </p>
      ) : (
        <ul className="divide-y divide-border border border-border">
          {allNodes.map((node) => {
            const isPrimary = node.id === primaryId
            const checked = isPrimary || selected.includes(node.id)
            const disabled =
              isPrimary || (!!unsupported && !checked) || update.isPending
            return (
              <li key={node.id}>
                <label
                  className={`flex items-center gap-3 px-3 py-2.5 text-xs ${
                    disabled ? "cursor-default" : "cursor-pointer"
                  }`}
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    disabled={disabled}
                    onChange={(e) => toggle(node.id, e.target.checked)}
                    aria-label={`Run on ${node.name}`}
                  />
                  <Server className="size-3.5 shrink-0 text-muted-foreground" />
                  <span className="min-w-0 flex-1 truncate font-medium text-foreground">
                    {node.name}
                  </span>
                  <span className="font-mono text-muted-foreground">
                    {node.publicIp || node.ipAddress}
                  </span>
                  {isPrimary && (
                    <span className="border border-border px-1.5 py-0.5 text-[10px] tracking-wide text-muted-foreground uppercase">
                      Primary
                    </span>
                  )}
                  {node.status !== "online" && (
                    <span className="text-[10px] tracking-wide text-destructive uppercase">
                      {node.status}
                    </span>
                  )}
                </label>
              </li>
            )
          })}
        </ul>
      )}

      {unsupported && (
        <p className="text-xs text-muted-foreground">
          This service runs on its primary node only: {unsupported}.
        </p>
      )}
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
      {pendingDeploy && !dirty && (
        <p className="text-xs text-muted-foreground">
          The new nodes serve this service after the next deploy.
        </p>
      )}

      <div className="flex items-center justify-end gap-2">
        {pendingDeploy && !dirty && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="gap-1.5 text-xs"
            disabled={deploy.isPending}
            onClick={() =>
              deploy.mutate(undefined, {
                onSuccess: () => setPendingDeploy(false),
                onError: (e) =>
                  setError(
                    e instanceof Error ? e.message : "Could not start a deploy."
                  ),
              })
            }
          >
            <Rocket className="size-3.5" />
            Deploy now
          </Button>
        )}
        <Button
          type="button"
          size="sm"
          className="gap-1.5 text-xs"
          disabled={!dirty || update.isPending}
          onClick={save}
        >
          <Save className="size-3.5" />
          Save nodes
        </Button>
      </div>
    </div>
  )
}
