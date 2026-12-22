"use client"

import * as React from "react"
import { Boxes, FileCode2, Package, Rocket } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { usePlatformData } from "@/context/platform-data-context"
import { useCreateService } from "@/hooks/use-services"
import { useZodForm } from "@/hooks/use-zod-form"
import {
  advancedHasProblem,
  defaultTargetNode,
  groupReposByAccount,
  slugify,
  sourceModeForType,
  type CreateServiceForm,
  type SourceMode,
} from "@/lib/create-service"
import { serviceSchema } from "@/lib/create-service-schema"
import { DEFAULT_GITLAB_REGISTRY, gitlabImageRepository } from "@/lib/ci-templates"
import { rotateDeployHook, type DeployHook } from "@/services/deploy-hook.service"
import { triggerDeploy } from "@/services/deployments.service"
import { DeployHookSetup } from "./deploy-hook-panel"
import { buildGitHubCloneUrl, normalizeRepositoryUrl } from "@/lib/git"
import { blocksNewDomains } from "@/lib/ingress"
import { validatePortMapping } from "@/lib/ports"
import { normalizeServiceVolumes, validateServiceVolume } from "@/lib/volumes"
import {
  SERVICE_TYPE,
  type PortMapping,
  type ServiceType,
} from "@/types/platform"

import { AdvancedSection } from "./create-service/advanced-section"
import { DeployTypeTabs } from "./create-service/deploy-type-tabs"
import { ServiceSection } from "./create-service/service-section"
import { SourceSection } from "./create-service/source-section"
import {
  COMPOSE_TEMPLATES,
  DEFAULT_ENV_VARS,
  swapEnvVars,
  templateEnvVars,
} from "./create-service/templates"

const TYPE_COPY: Record<
  ServiceType,
  { title: string; description: string; target: string }
> = {
  [SERVICE_TYPE.DOCKERFILE]: {
    title: "Create Application Service",
    description:
      "Containerized workload built via Dockerfile and dispatched through gRPC",
    target: "Application",
  },
  [SERVICE_TYPE.IMAGE]: {
    title: "Deploy Container Image",
    description:
      "Deploy a pre-built Docker or OCI image directly from a registry",
    target: "Container Image",
  },
  [SERVICE_TYPE.COMPOSE]: {
    title: "Create Docker Compose Stack",
    description:
      "One or more containers described in a compose file, running together on one node",
    target: "Compose",
  },
}

const TYPE_ICON = {
  [SERVICE_TYPE.DOCKERFILE]: FileCode2,
  [SERVICE_TYPE.IMAGE]: Package,
  [SERVICE_TYPE.COMPOSE]: Boxes,
}

function initialForm(
  type: ServiceType,
  nodes: { id: string }[]
): CreateServiceForm {
  return {
    type,
    name: "",
    slug: "",
    sourceMode: "github",
    selectedAccount: "",
    selectedRepo: "",
    gitBranch: "main",
    publicGitUrl: "",
    gitlabProject: "",
    gitlabRegistry: DEFAULT_GITLAB_REGISTRY,
    dockerImage: "",
    selectedComposeTemplate: COMPOSE_TEMPLATES[0].id,
    composeYaml: COMPOSE_TEMPLATES[0].content,
    domainsInput: "",
    targetNode: defaultTargetNode(nodes),
    cpuLimit: 1,
    memoryLimitMb: 1024,
    hostPort: "8080",
    containerPort: "8080",
    extraPortMappings: [],
    publishToHost: false,
    replicas: 1,
    envVars: DEFAULT_ENV_VARS,
    volumes: [],
  }
}

// Moving in or out of a template also swaps what the template fills in: its
// port, its generated passwords and, unless the operator typed one, the name.
function withSourceMode(
  form: CreateServiceForm,
  sourceMode: SourceMode
): CreateServiceForm {
  if (sourceMode === form.sourceMode) return form
  const next = { ...form, sourceMode }
  const tmpl = COMPOSE_TEMPLATES.find(
    (t) => t.id === form.selectedComposeTemplate
  )
  if (!tmpl) return next
  if (sourceMode === "template") return withTemplate(next, tmpl.id)
  if (form.sourceMode !== "template") return next
  return {
    ...next,
    containerPort: "8080",
    envVars: swapEnvVars(form.envVars, tmpl.secrets, DEFAULT_ENV_VARS),
    ...(form.name === tmpl.id ? { name: "", slug: "" } : {}),
  }
}

function withTemplate(form: CreateServiceForm, id: string): CreateServiceForm {
  const tmpl = COMPOSE_TEMPLATES.find((t) => t.id === id)
  if (!tmpl) return form
  const previous = COMPOSE_TEMPLATES.find(
    (t) => t.id === form.selectedComposeTemplate
  )
  const filledIn = [
    ...DEFAULT_ENV_VARS.map((row) => row.key),
    ...(previous?.secrets ?? []),
  ]
  return {
    ...form,
    selectedComposeTemplate: id,
    // Edits to the YAML survive leaving the template source and coming back.
    composeYaml: previous?.id === id ? form.composeYaml : tmpl.content,
    containerPort: String(tmpl.port),
    envVars: swapEnvVars(form.envVars, filledIn, templateEnvVars(tmpl)),
    ...(!form.name || form.name === previous?.id
      ? { name: tmpl.id, slug: tmpl.id }
      : {}),
  }
}

interface CreateServiceContentProps {
  projectId: string
  initialType: ServiceType
  onClose: () => void
}

function CreateServiceContent({
  projectId,
  initialType,
  onClose,
}: CreateServiceContentProps) {
  const { addAuditLog, nodes, refresh, syncedRepos } = usePlatformData()
  const accounts = React.useMemo(
    () => groupReposByAccount(syncedRepos),
    [syncedRepos]
  )
  const createServiceMutation = useCreateService()
  const { errors, validate, clearError, setErrors } = useZodForm(serviceSchema)

  const [draft, setForm] = React.useState(() => initialForm(initialType, nodes))
  const set = React.useCallback(
    (patch: Partial<CreateServiceForm>) =>
      setForm((current) => ({ ...current, ...patch })),
    []
  )
  // Nodes can arrive after the dialog opens; until one is picked, the first
  // node is the target.
  const form = draft.targetNode
    ? draft
    : { ...draft, targetNode: defaultTargetNode(nodes) }

  const [advancedOpen, setAdvancedOpen] = React.useState(false)
  const [portMappingError, setPortMappingError] = React.useState<string | null>(
    null
  )
  const [volumeError, setVolumeError] = React.useState<string | null>(null)
  const [submitError, setSubmitError] = React.useState<string | null>(null)
  const [gitlabResult, setGitlabResult] = React.useState<{
    hook?: DeployHook
    error?: string
    serviceName: string
    branch: string
  } | null>(null)

  const formRef = React.useRef<HTMLFormElement>(null)
  const pendingFocus = React.useRef(false)
  const [focusTick, setFocusTick] = React.useState(0)

  // After a failed Deploy, open Advanced when the problem is inside it, then
  // scroll to the first field that complains.
  React.useEffect(() => {
    if (!pendingFocus.current) return
    if (
      !advancedOpen &&
      advancedHasProblem(errors, [portMappingError, volumeError])
    ) {
      setAdvancedOpen(true)
      return
    }
    pendingFocus.current = false
    const target = formRef.current?.querySelector<HTMLElement>(
      '[aria-invalid="true"], [data-invalid="true"] :is(input, button, select, textarea), [role="alert"]'
    )
    const box = formRef.current
    if (box && target) {
      const offset =
        target.getBoundingClientRect().top - box.getBoundingClientRect().top
      box.scrollTo({
        top: box.scrollTop + offset - box.clientHeight / 3,
        behavior: "smooth",
      })
    }
    target?.focus({ preventScroll: true })
  }, [errors, advancedOpen, portMappingError, volumeError, focusTick])

  const failSubmit = () => {
    pendingFocus.current = true
    setFocusTick((tick) => tick + 1)
  }

  const handleTypeChange = (type: ServiceType) => {
    setForm((current) => ({
      ...withSourceMode(current, sourceModeForType(current.sourceMode, type)),
      type,
      ...(type === SERVICE_TYPE.IMAGE && current.name === current.selectedRepo
        ? { name: "", slug: "" }
        : {}),
    }))
    setErrors({})
    setSubmitError(null)
  }

  const currentAccount = accounts.find(
    (a) => a.username === form.selectedAccount
  )

  const handleAccountChange = (account: string) => {
    clearError("selectedAccount")
    const next = accounts.find((a) => a.username === account)
    const first = next?.repos[0]
    set(
      first
        ? {
            selectedAccount: account,
            selectedRepo: first.name,
            gitBranch: first.defaultBranch,
            name: first.name,
            slug: first.name,
          }
        : { selectedAccount: account }
    )
  }

  const handleRepoChange = (repoName: string) => {
    clearError("selectedRepo")
    const repo = currentAccount?.repos.find((r) => r.name === repoName)
    set(
      repo
        ? {
            selectedRepo: repoName,
            gitBranch: repo.defaultBranch,
            name: repo.name,
            slug: repo.name,
          }
        : { selectedRepo: repoName }
    )
  }

  const handlePublicUrlChange = (url: string) => {
    clearError("publicGitUrl")
    const repoName = url
      .replace(/\.git$/, "")
      .split("/")
      .filter(Boolean)
      .pop()
    set(
      repoName && (!form.name || form.name === "new-service")
        ? { publicGitUrl: url, name: repoName, slug: slugify(repoName) }
        : { publicGitUrl: url }
    )
  }

  const handleGitlabProjectChange = (path: string) => {
    clearError("gitlabProject")
    const projectName = path.trim().split("/").filter(Boolean).pop()
    set(
      projectName && (!form.name || form.name === form.selectedRepo)
        ? { gitlabProject: path, name: projectName, slug: slugify(projectName) }
        : { gitlabProject: path }
    )
  }

  const handleImageChange = (value: string) => {
    clearError("dockerImage")
    const cleanName = value
      .trim()
      .split("/")
      .pop()
      ?.split(":")[0]
      ?.replace(/[^a-zA-Z0-9-]/g, "-")
      .toLowerCase()
    set(
      cleanName && (!form.name || form.name === form.selectedRepo)
        ? { dockerImage: value, name: cleanName, slug: cleanName }
        : { dockerImage: value }
    )
  }

  const handleTemplateChange = (id: string) => {
    if (id === form.selectedComposeTemplate) return
    clearError("selectedComposeTemplate")
    clearError("composeYaml")
    setForm((current) => withTemplate(current, id))
  }

  const selectedNode = nodes.find((n) => n.id === form.targetNode) || nodes[0]
  const noIngress = blocksNewDomains(selectedNode)

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    if (createServiceMutation.isPending) return
    // The schema still carries fields the dialog no longer asks for
    // (description, build path, reservations, restart policy) because the
    // API does not accept them; feed it neutral defaults, never user input.
    if (
      !validate({
        ...form,
        description: "",
        rootDirectory: "/",
        cpuReservation: 0.05,
        memoryReservationMb: 32,
        restartPolicy: "unless-stopped",
      })
    ) {
      failSubmit()
      return
    }

    const fromGitlabCi =
      form.type !== SERVICE_TYPE.IMAGE && form.sourceMode === "gitlab_ci"
    // GitLab CI/CD pushes an image and GoPloy pulls it, so the service is an
    // image service whose tag the pipeline moves on every deploy.
    const isImageService = form.type === SERVICE_TYPE.IMAGE || fromGitlabCi
    const fromTemplate =
      form.type === SERVICE_TYPE.COMPOSE && form.sourceMode === "template"
    const imageRef = fromGitlabCi
      ? `${gitlabImageRepository(form.gitlabRegistry, form.gitlabProject)}:latest`
      : form.dockerImage.trim()
    const gitRepoUrl = isImageService
      ? ""
      : form.sourceMode === "github"
        ? buildGitHubCloneUrl(form.selectedAccount, form.selectedRepo)
        : form.sourceMode === "public_url"
          ? normalizeRepositoryUrl(form.publicGitUrl)
          : ""

    const parsedDomains = (noIngress ? "" : form.domainsInput)
      .split(",")
      .map((d) => d.trim())
      .filter(Boolean)

    const nonEmptyVolumes = form.volumes.filter(
      (v) => v.source.trim().length > 0 || v.target.trim().length > 0
    )
    for (const vol of nonEmptyVolumes) {
      const err = validateServiceVolume(vol)
      if (err) {
        setVolumeError(err)
        failSubmit()
        return
      }
    }
    setVolumeError(null)
    const cleanVolumes = normalizeServiceVolumes(nonEmptyVolumes)

    const environmentVars: Record<string, string> = {}
    for (const row of form.envVars) {
      if (row.key.trim().length > 0) environmentVars[row.key] = row.value
    }

    // The primary host port only exists when publishing to the host; send it
    // as an explicit mapping so the chosen host port is the one bound.
    const validExtraPorts: PortMapping[] = form.publishToHost
      ? [
          {
            host: Number.parseInt(form.hostPort, 10) || 0,
            container: Number.parseInt(form.containerPort, 10) || 0,
            protocol: "tcp",
          },
        ]
      : []
    for (const pm of form.extraPortMappings) {
      const err = validatePortMapping(pm, validExtraPorts)
      if (err) {
        setPortMappingError(err)
        failSubmit()
        return
      }
      validExtraPorts.push(pm)
    }
    setPortMappingError(null)

    const name = form.name.trim()
    setSubmitError(null)
    let created: { id: string; slug: string; name: string }
    try {
      created = await createServiceMutation.mutateAsync({
        projectId,
        nodeId: form.targetNode,
        name,
        slug: form.slug || name.toLowerCase(),
        type: fromGitlabCi ? SERVICE_TYPE.IMAGE : form.type,
        repository: gitRepoUrl || "",
        branch: isImageService ? "" : form.gitBranch || "main",
        dockerfile: "",
        image: isImageService ? imageRef : "",
        // A Compose stack from git uses the repository's own compose file;
        // never substitute a sample stack the operator did not write.
        composeFile: fromTemplate ? form.composeYaml : "",
        ports: [Number.parseInt(form.containerPort, 10) || 8080],
        ...(validExtraPorts.length > 0
          ? { portMappings: validExtraPorts }
          : {}),
        domains: parsedDomains,
        environmentVars,
        ...(cleanVolumes.length > 0 ? { volumes: cleanVolumes } : {}),
        publishToHost: form.publishToHost,
        limits: {
          cpuCores: Number(form.cpuLimit) || 1,
          memoryMb: Number(form.memoryLimitMb) || 512,
        },
        replicas: form.replicas,
      })
    } catch (err) {
      setSubmitError(
        err instanceof Error && err.message
          ? err.message
          : "Failed to create service."
      )
      return
    }

    // A template is complete as it is, so it starts right away.
    let deployError: string | null = null
    if (fromTemplate) {
      try {
        await triggerDeploy(created.id)
      } catch (err) {
        deployError = err instanceof Error ? err.message : "Unknown error."
      }
    }

    await refresh()

    addAuditLog({
      action: "service.create",
      category: "project",
      actor: { name: "Console Operator", type: "user" },
      target: `${name} (${TYPE_COPY[form.type].target})`,
      details: `Created service on node ${form.targetNode} with ${form.cpuLimit} vCPU, ${form.memoryLimitMb}MB RAM limit`,
      status: "success",
    })

    if (deployError !== null) {
      setSubmitError(
        `${name} was created, but its deploy did not start: ${deployError} Close this form and press Deploy on the service.`
      )
      return
    }

    if (fromGitlabCi) {
      // Issue the token now so the pipeline can be wired up before the dialog
      // closes. Issuing needs an admin; anyone else gets it from an admin later.
      try {
        const hook = await rotateDeployHook(created.id)
        setGitlabResult({
          hook,
          serviceName: created.slug || name,
          branch: form.gitBranch || "main",
        })
      } catch (err) {
        setGitlabResult({
          error:
            err instanceof Error && err.message
              ? err.message
              : "Could not issue a deploy hook token.",
          serviceName: created.slug || name,
          branch: form.gitBranch || "main",
        })
      }
      return
    }

    onClose()
  }

  const copy = TYPE_COPY[form.type]
  const TypeIcon = TYPE_ICON[form.type]
  const section = { form, set, errors, clearError }

  if (gitlabResult) {
    return (
      <GitLabCiReady result={gitlabResult} onDone={onClose} />
    )
  }

  return (
    <>
      <div className="border-b border-border px-6 py-4 pr-12">
        <div className="flex items-center gap-3">
          <div className="flex size-9 shrink-0 items-center justify-center border border-primary/30 bg-primary/10 text-primary">
            <TypeIcon className="size-5" />
          </div>
          <DialogHeader className="min-w-0 gap-1 p-0">
            <DialogTitle className="text-base font-semibold text-foreground">
              {copy.title}
            </DialogTitle>
            <DialogDescription className="text-xs text-muted-foreground">
              {copy.description}
            </DialogDescription>
          </DialogHeader>
        </div>
      </div>

      <div className="border-b border-border px-6 py-3">
        <DeployTypeTabs type={form.type} onChange={handleTypeChange} />
      </div>

      <form
        ref={formRef}
        id="create-service-form"
        onSubmit={handleCreate}
        noValidate
        className="max-h-[min(66vh,calc(100dvh-16rem))] space-y-6 overflow-y-auto px-6 py-5"
      >
        <SourceSection
          {...section}
          accounts={accounts}
          onAccountChange={handleAccountChange}
          onRepoChange={handleRepoChange}
          onPublicUrlChange={handlePublicUrlChange}
          onGitlabProjectChange={handleGitlabProjectChange}
          onImageChange={handleImageChange}
          onTemplateChange={handleTemplateChange}
          onSourceModeChange={(mode) =>
            setForm((current) => withSourceMode(current, mode))
          }
        />

        <ServiceSection {...section} noIngress={noIngress} />

        <AdvancedSection
          {...section}
          nodes={nodes}
          open={advancedOpen}
          onToggle={() => setAdvancedOpen((open) => !open)}
          portMappingError={portMappingError}
          volumeError={volumeError}
          onPortMappingChange={() => setPortMappingError(null)}
          onVolumeChange={() => setVolumeError(null)}
        />
      </form>

      {submitError && (
        <div
          role="alert"
          className="mx-6 mb-3 border border-rose-500/40 bg-rose-500/10 px-3 py-2.5 text-xs text-rose-500"
        >
          {submitError}
        </div>
      )}

      <DialogFooter className="flex-row items-center justify-end gap-2 border-t border-border bg-card/40 px-6 py-3.5">
        <DialogClose
          render={
            <Button variant="outline" size="sm" className="text-xs">
              Cancel
            </Button>
          }
        />
        <Button
          type="submit"
          form="create-service-form"
          size="sm"
          disabled={createServiceMutation.isPending}
          className="gap-1.5 text-xs font-semibold"
        >
          <Rocket className="size-3.5" />
          <span>
            {form.type !== SERVICE_TYPE.IMAGE && form.sourceMode === "gitlab_ci"
              ? createServiceMutation.isPending
                ? "Creating..."
                : "Create and connect"
              : createServiceMutation.isPending
                ? "Deploying..."
                : "Deploy"}
          </span>
        </Button>
      </DialogFooter>
    </>
  )
}

/** Shown after a GitLab CI/CD service is created: what to paste into GitLab. */
function GitLabCiReady({
  result,
  onDone,
}: {
  result: { hook?: DeployHook; error?: string; serviceName: string; branch: string }
  onDone: () => void
}) {
  return (
    <>
      <div className="border-b border-border px-6 py-4 pr-12">
        <DialogHeader className="min-w-0 gap-1 p-0">
          <DialogTitle className="text-base font-semibold text-foreground">
            Connect GitLab CI/CD
          </DialogTitle>
          <DialogDescription className="text-xs text-muted-foreground">
            {result.serviceName} is created. It deploys when its pipeline
            calls the deploy hook.
          </DialogDescription>
        </DialogHeader>
      </div>
      <div className="max-h-[min(66vh,calc(100dvh-16rem))] space-y-5 overflow-y-auto px-6 py-5">
        {result.hook ? (
          <>
            <ol className="list-decimal space-y-1 pl-4 text-xs text-muted-foreground">
              <li>
                In GitLab, open{" "}
                <span className="font-medium text-foreground">
                  Settings → CI/CD → Variables
                </span>{" "}
                and add the two values below. Mark the token Masked and
                Protected.
              </li>
              <li>
                Commit the <code className="font-mono">.gitlab-ci.yml</code>{" "}
                below to the root of the repository, next to its Dockerfile.
              </li>
              <li>
                Push to <code className="font-mono">{result.branch}</code>.
                The deployment appears under this service&apos;s Deployments.
              </li>
            </ol>
            <DeployHookSetup
              hook={result.hook}
              token={result.hook.token}
              kind="image"
              serviceName={result.serviceName}
              branch={result.branch}
            />
          </>
        ) : (
          <p
            role="alert"
            className="border border-amber-500/40 bg-amber-500/10 px-3 py-2.5 text-xs text-amber-700 dark:text-amber-400"
          >
            The service is created, but its deploy hook token was not issued:{" "}
            {result.error} An admin can issue it under the service&apos;s
            Settings → General → CI/CD deploy hook.
          </p>
        )}
      </div>
      <DialogFooter className="flex-row items-center justify-end gap-2 border-t border-border bg-card/40 px-6 py-3.5">
        <Button size="sm" className="text-xs font-semibold" onClick={onDone}>
          Done
        </Button>
      </DialogFooter>
    </>
  )
}

export function CreateServiceDialog({
  projectId,
  children,
  open,
  onOpenChange,
  initialType = SERVICE_TYPE.DOCKERFILE,
}: {
  projectId: string
  children?: React.ReactNode
  open?: boolean
  onOpenChange?: (open: boolean) => void
  initialType?: ServiceType
}) {
  const [internalOpen, setInternalOpen] = React.useState(false)
  const isControlled = open !== undefined
  const isOpen = isControlled ? open : internalOpen
  const setIsOpen = isControlled ? onOpenChange! : setInternalOpen

  return (
    <Dialog open={isOpen} onOpenChange={setIsOpen}>
      {children && <DialogTrigger render={children as React.ReactElement} />}
      <DialogContent className="gap-0 overflow-hidden p-0 sm:max-w-3xl md:max-w-4xl">
        {isOpen && (
          <CreateServiceContent
            key={`${projectId}-${initialType}`}
            projectId={projectId}
            initialType={initialType}
            onClose={() => setIsOpen(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
