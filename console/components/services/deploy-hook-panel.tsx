"use client"

import * as React from "react"
import {
  Check,
  Copy,
  Download,
  KeyRound,
  Loader2,
  RefreshCw,
  Webhook,
} from "lucide-react"

import { Button } from "@/components/ui/button"
import { ConfirmDialog, type ConfirmAction } from "@/components/ui/confirm-dialog"
import {
  useDeployHook,
  useDisableDeployHook,
  useRotateDeployHook,
} from "@/hooks/use-deploy-hook"
import {
  curlDeployCommand,
  DEPLOY_HOOK_TOKEN_VARIABLE,
  DEPLOY_HOOK_URL_VARIABLE,
  gitlabCiTemplate,
  type PipelineKind,
} from "@/lib/ci-templates"
import { copyToClipboard } from "@/lib/clipboard"
import { cn } from "@/lib/utils"
import type { DeployHook } from "@/services/deploy-hook.service"
import { SERVICE_TYPE, type ProjectService } from "@/types/platform"

function useCopied() {
  const [copied, setCopied] = React.useState(false)
  React.useEffect(() => {
    if (!copied) return
    const t = setTimeout(() => setCopied(false), 1500)
    return () => clearTimeout(t)
  }, [copied])
  const copy = async (text: string) => setCopied(await copyToClipboard(text))
  return { copied, copy }
}

/** One value with its CI/CD variable name and a copy button. */
export function CopyField({
  label,
  variable,
  value,
  hint,
}: {
  label: string
  variable?: string
  value: string
  hint?: string
}) {
  const { copied, copy } = useCopied()
  return (
    <div className="space-y-1">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-xs font-medium text-foreground">{label}</span>
        {variable && (
          <code className="font-mono text-[11px] text-muted-foreground">
            {variable}
          </code>
        )}
      </div>
      <div className="flex items-stretch border border-border bg-muted/40">
        <code className="min-w-0 flex-1 truncate px-2.5 py-2 font-mono text-xs text-foreground">
          {value}
        </code>
        <button
          type="button"
          onClick={() => copy(value)}
          aria-label={copied ? `Copied ${label}` : `Copy ${label}`}
          className="flex w-9 shrink-0 items-center justify-center border-l border-border text-muted-foreground transition-colors hover:bg-background hover:text-foreground"
        >
          {copied ? (
            <Check className="size-3.5 text-emerald-500" />
          ) : (
            <Copy className="size-3.5" />
          )}
        </button>
      </div>
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  )
}

/** A pipeline file with copy and download. */
export function PipelineTemplate({
  content,
  filename,
}: {
  content: string
  filename: string
}) {
  const { copied, copy } = useCopied()
  const download = () => {
    const url = URL.createObjectURL(new Blob([content], { type: "text/yaml" }))
    const a = document.createElement("a")
    a.href = url
    a.download = filename
    a.click()
    URL.revokeObjectURL(url)
  }
  return (
    <div className="border border-border">
      <div className="flex items-center justify-between gap-2 border-b border-border bg-muted/40 px-3 py-1.5">
        <code className="font-mono text-xs text-foreground">{filename}</code>
        <div className="flex gap-1">
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-7 gap-1.5 px-2 text-xs"
            onClick={() => copy(content)}
          >
            {copied ? (
              <Check className="size-3.5 text-emerald-500" />
            ) : (
              <Copy className="size-3.5" />
            )}
            {copied ? "Copied" : "Copy"}
          </Button>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-7 gap-1.5 px-2 text-xs"
            onClick={download}
          >
            <Download className="size-3.5" />
            Download
          </Button>
        </div>
      </div>
      <pre className="max-h-72 overflow-auto bg-card p-3 font-mono text-[11px] leading-relaxed text-foreground">
        {content}
      </pre>
    </div>
  )
}

export function pipelineKindFor(service: Pick<ProjectService, "type" | "gitRepo">): PipelineKind {
  return service.type === SERVICE_TYPE.IMAGE || !service.gitRepo ? "image" : "git"
}

/** The values a pipeline needs, the token while it is still shown, and the template. */
export function DeployHookSetup({
  hook,
  token,
  kind,
  serviceName,
  branch,
}: {
  hook: DeployHook
  token?: string
  kind: PipelineKind
  serviceName: string
  branch: string
}) {
  const [tab, setTab] = React.useState<"gitlab" | "curl">("gitlab")
  return (
    <div className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2">
        <CopyField
          label="Deploy URL"
          variable={DEPLOY_HOOK_URL_VARIABLE}
          value={hook.url}
        />
        {token ? (
          <CopyField
            label="Deploy token"
            variable={DEPLOY_HOOK_TOKEN_VARIABLE}
            value={token}
            hint="Shown once. Save it as a Masked and Protected variable."
          />
        ) : (
          <div className="space-y-1">
            <span className="text-xs font-medium text-foreground">
              Deploy token
            </span>
            <p className="border border-dashed border-border px-2.5 py-2 font-mono text-xs text-muted-foreground">
              {hook.tokenPrefix ? `${hook.tokenPrefix}…` : "none issued"}
            </p>
            <p className="text-xs text-muted-foreground">
              The token is only shown when it is issued. Rotate to get a new one.
            </p>
          </div>
        )}
      </div>

      <div className="flex gap-1 border-b border-border" role="tablist" aria-label="Pipeline">
        {(
          [
            ["gitlab", "GitLab CI/CD"],
            ["curl", "Any CI (curl)"],
          ] as const
        ).map(([id, label]) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={tab === id}
            onClick={() => setTab(id)}
            className={cn(
              "-mb-px border-b-2 px-3 py-1.5 text-xs font-medium transition-colors",
              tab === id
                ? "border-primary text-foreground"
                : "border-transparent text-muted-foreground hover:text-foreground"
            )}
          >
            {label}
          </button>
        ))}
      </div>

      {tab === "gitlab" ? (
        <PipelineTemplate
          filename=".gitlab-ci.yml"
          content={gitlabCiTemplate({ kind, serviceName, branch, hookUrl: hook.url })}
        />
      ) : (
        <PipelineTemplate
          filename="deploy.sh"
          content={curlDeployCommand(hook.url, kind) + "\n"}
        />
      )}

      {kind === "image" && (
        <p className="text-xs text-muted-foreground">
          GoPloy pulls the image itself: under{" "}
          <span className="font-medium text-foreground">
            Settings → Docker Registries
          </span>{" "}
          add the registry (for GitLab,{" "}
          <code className="font-mono">registry.gitlab.com</code> with a deploy
          token that has <code className="font-mono">read_registry</code>). A
          pipeline may change the tag, never the repository.
        </p>
      )}
    </div>
  )
}

/** Service settings card: issue, rotate or disable the deploy hook. */
export function ServiceDeployHook({ service }: { service: ProjectService }) {
  const hook = useDeployHook(service.id)
  const rotate = useRotateDeployHook(service.id)
  const disable = useDisableDeployHook(service.id)
  const [token, setToken] = React.useState<string | undefined>()
  const [confirmAction, setConfirmAction] =
    React.useState<ConfirmAction | null>(null)
  const [error, setError] = React.useState<string | null>(null)

  // Compose stacks and databases are not deployed from a pipeline.
  if (service.type !== SERVICE_TYPE.DOCKERFILE && service.type !== SERVICE_TYPE.IMAGE) {
    return null
  }

  const onRotate = () => {
    setError(null)
    rotate.mutate(undefined, {
      onSuccess: (h) => setToken(h.token),
      onError: (e) =>
        setError(e instanceof Error ? e.message : "Could not issue a token."),
    })
  }
  const onDisable = () =>
    setConfirmAction({
      title: "Disable the deploy hook?",
      description:
        "Its token is deleted, so pipelines that use it can no longer deploy. Turning the hook on again issues a new token.",
      confirmLabel: "Disable hook",
      onConfirm: async () => {
        setError(null)
        await disable.mutateAsync()
        setToken(undefined)
      },
    })

  const data = hook.data
  const enabled = Boolean(data?.enabled)
  const kind = pipelineKindFor(service)

  return (
    <div className="tk-enter space-y-4 border border-border bg-card p-5 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-border pb-4">
        <div>
          <h2 className="flex items-center gap-2 text-sm font-semibold text-foreground">
            <Webhook className="size-4 text-muted-foreground" />
            CI/CD deploy hook
            <span
              className={cn(
                "inline-flex items-center gap-1 border px-1.5 py-0.5 text-[11px] font-medium",
                enabled
                  ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400"
                  : "border-border text-muted-foreground"
              )}
            >
              <span className={cn("size-1.5", enabled ? "bg-emerald-500" : "bg-muted-foreground")} />
              {enabled ? "On" : "Off"}
            </span>
          </h2>
          <p className="mt-1 text-xs text-muted-foreground">
            {kind === "image"
              ? "A pipeline builds and pushes the image, then calls this URL with the new tag."
              : "A pipeline calls this URL after a push; GoPloy builds the commit it sends."}
            {data?.lastUsedAt &&
              ` Last used ${new Date(data.lastUsedAt).toLocaleString()}.`}
          </p>
        </div>
        <div className="flex gap-2">
          {enabled && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="text-xs"
              disabled={disable.isPending}
              onClick={onDisable}
            >
              Disable
            </Button>
          )}
          <Button
            type="button"
            size="sm"
            className="gap-1.5 text-xs"
            disabled={rotate.isPending}
            onClick={onRotate}
          >
            {rotate.isPending ? (
              <Loader2 className="size-3.5 animate-spin" />
            ) : enabled ? (
              <RefreshCw className="size-3.5" />
            ) : (
              <KeyRound className="size-3.5" />
            )}
            {enabled ? "Rotate token" : "Create token"}
          </Button>
        </div>
      </div>

      {error && (
        <p role="alert" className="text-xs text-rose-500">
          {error}
        </p>
      )}

      {hook.isLoading ? (
        <p className="text-xs text-muted-foreground">Loading…</p>
      ) : data && (enabled || token) ? (
        <DeployHookSetup
          hook={data}
          token={token}
          kind={kind}
          serviceName={service.slug || service.name}
          branch={service.gitBranch || "main"}
        />
      ) : (
        <p className="text-xs text-muted-foreground">
          Create a token to deploy this service from GitLab CI/CD or any other
          pipeline. Rotating it invalidates the previous token at once.
        </p>
      )}

      <ConfirmDialog
        action={confirmAction}
        onClose={() => setConfirmAction(null)}
      />
    </div>
  )
}
