import Link from "next/link"
import { GitBranch, Globe, Layers, Package, Workflow } from "lucide-react"

import { CodeEditor } from "@/components/ui/code-editor"
import { Field, FieldError, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  SearchableSelect,
  type SelectOption,
} from "@/components/ui/searchable-select"
import { gitlabImageRepository } from "@/lib/ci-templates"
import {
  sourceModesFor,
  type GitHubAccountGroup,
  type SourceMode,
} from "@/lib/create-service"
import { cn } from "@/lib/utils"
import { SERVICE_TYPE } from "@/types/platform"

import { COMPOSE_TEMPLATES } from "./templates"
import { choiceClass, type SectionProps } from "./shared"

const GITHUB_MARK =
  "M12 0C5.37 0 0 5.37 0 12c0 5.31 3.435 9.795 8.205 11.385.6.105.825-.255.825-.57 0-.285-.015-1.23-.015-2.235-3.015.555-3.795-.735-4.035-1.41-.135-.345-.72-1.41-1.23-1.695-.42-.225-1.02-.78-.015-.795.945-.015 1.62.87 1.845 1.23 1.08 1.815 2.805 1.305 3.495.99.105-.78.42-1.305.765-1.605-2.67-.3-5.46-1.335-5.46-5.925 0-1.305.465-2.385 1.23-3.225-.12-.3-.54-1.53.12-3.18 0 0 1.005-.315 3.3 1.23.96-.27 1.98-.405 3-.405s2.04.135 3 .405c2.295-1.56 3.3-1.23 3.3-1.23.66 1.65.24 2.88.12 3.18.765.84 1.23 1.905 1.23 3.225 0 4.605-2.805 5.625-5.475 5.925.435.375.81 1.095.81 2.22 0 1.605-.015 2.895-.015 3.3 0 .315.225.69.825.57A12.02 12.02 0 0024 12c0-6.63-5.37-12-12-12z"

const SOURCE_MODE_UI: Record<
  SourceMode,
  { label: string; aria: string; icon: React.ReactNode }
> = {
  github: {
    label: "GitHub",
    aria: "Deploy from GitHub Account",
    icon: (
      <svg
        className="size-3.5 shrink-0 fill-current"
        viewBox="0 0 24 24"
        aria-hidden="true"
      >
        <path d={GITHUB_MARK} />
      </svg>
    ),
  },
  public_url: {
    label: "Public URL",
    aria: "Deploy from Public Git URL",
    icon: <Globe className="size-3.5 shrink-0" />,
  },
  gitlab_ci: {
    label: "GitLab CI/CD",
    aria: "Deploy from GitLab CI/CD",
    icon: <Workflow className="size-3.5 shrink-0" />,
  },
  template: {
    label: "Template",
    aria: "Deploy from Stack Template",
    icon: <Layers className="size-3.5 shrink-0" />,
  },
}

interface SourceSectionProps extends SectionProps {
  accounts: GitHubAccountGroup[]
  onAccountChange: (account: string) => void
  onRepoChange: (repo: string) => void
  onPublicUrlChange: (url: string) => void
  onGitlabProjectChange: (path: string) => void
  onImageChange: (image: string) => void
  onTemplateChange: (id: string) => void
  onSourceModeChange: (mode: SourceMode) => void
}

function BranchField({
  value,
  label,
  errorId,
  error,
  onChange,
}: {
  value: string
  label: string
  errorId: string
  error?: string
  onChange: (value: string) => void
}) {
  return (
    <Field data-invalid={Boolean(error)}>
      <FieldLabel className="text-xs">{label}</FieldLabel>
      <div className="relative">
        <GitBranch className="absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" />
        <Input
          placeholder="main"
          value={value}
          onChange={(event) => onChange(event.target.value)}
          aria-invalid={Boolean(error)}
          aria-describedby={error ? errorId : undefined}
          className="pl-8 font-mono text-xs"
        />
      </div>
      <FieldError id={errorId} className="text-xs">
        {error}
      </FieldError>
    </Field>
  )
}

export function SourceSection({
  form,
  set,
  errors,
  clearError,
  accounts,
  onAccountChange,
  onRepoChange,
  onPublicUrlChange,
  onGitlabProjectChange,
  onImageChange,
  onTemplateChange,
  onSourceModeChange,
}: SourceSectionProps) {
  const modes = sourceModesFor(form.type)
  const template = COMPOSE_TEMPLATES.find(
    (t) => t.id === form.selectedComposeTemplate
  )
  const currentAccount = accounts.find(
    (a) => a.username === form.selectedAccount
  )

  const accountOptions: SelectOption[] = accounts.map((acc) => ({
    value: acc.username,
    label: acc.username,
    description: `${acc.repos.length} repositories available`,
    badge: acc.type === "org" ? "Org" : "User",
  }))
  const repoOptions: SelectOption[] = (currentAccount?.repos ?? []).map(
    (repo) => ({
      value: repo.name,
      label: repo.name,
      badge: repo.isPrivate ? "Private" : "Public",
    })
  )

  const branchField = (branchLabel: string, prefix: string) => (
    <BranchField
      value={form.gitBranch}
      label={branchLabel}
      errorId={`${prefix}-branch-error`}
      error={errors.gitBranch}
      onChange={(value) => {
        set({ gitBranch: value })
        clearError("gitBranch")
      }}
    />
  )

  return (
    <section className="space-y-4" aria-labelledby="create-service-source">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3
          id="create-service-source"
          className="text-sm font-semibold text-foreground"
        >
          Source
        </h3>
        {modes.length > 0 && (
          <fieldset className="m-0 flex w-full min-w-0 gap-1.5 border-0 p-0 sm:w-auto">
            <legend className="sr-only">Source method</legend>
            {modes.map((mode) => {
              const ui = SOURCE_MODE_UI[mode]
              return (
                <button
                  key={mode}
                  type="button"
                  aria-label={ui.aria}
                  aria-pressed={form.sourceMode === mode}
                  onClick={() => onSourceModeChange(mode)}
                  className={cn(
                    "flex flex-1 items-center justify-center gap-1 border px-1.5 py-1.5 text-xs font-medium whitespace-nowrap transition-colors sm:flex-none sm:gap-1.5 sm:px-2.5",
                    choiceClass(form.sourceMode === mode)
                  )}
                >
                  {ui.icon}
                  <span>{ui.label}</span>
                </button>
              )
            })}
          </fieldset>
        )}
      </div>

      {form.type === SERVICE_TYPE.IMAGE && (
        <Field data-invalid={Boolean(errors.dockerImage)}>
          <FieldLabel className="text-xs">Container Image Reference</FieldLabel>
          <div className="relative">
            <Package className="absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" />
            <Input
              required
              placeholder="vaultwarden/server:latest"
              value={form.dockerImage}
              onChange={(e) => onImageChange(e.target.value)}
              aria-invalid={Boolean(errors.dockerImage)}
              aria-describedby={
                errors.dockerImage ? "service-docker-image-error" : undefined
              }
              className="pl-8 font-mono text-xs"
            />
          </div>
          <FieldError id="service-docker-image-error" className="text-xs">
            {errors.dockerImage}
          </FieldError>
          <span className="text-xs text-muted-foreground">
            Any Docker Hub, GHCR, or private registry reference, for example
            nginx:alpine.
          </span>
        </Field>
      )}

      {form.type !== SERVICE_TYPE.IMAGE && form.sourceMode === "github" && (
        <div className="space-y-4">
          {accounts.length === 0 && (
            <p className="text-xs text-muted-foreground">
              No GitHub repositories are connected yet.{" "}
              <Link
                href="/settings?tab=git"
                className="font-medium text-primary underline-offset-2 hover:underline"
              >
                Connect the GitHub App
              </Link>{" "}
              or use a public Git URL.
            </p>
          )}
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field data-invalid={Boolean(errors.selectedAccount)}>
              <FieldLabel className="text-xs">
                GitHub Account / Username
              </FieldLabel>
              <SearchableSelect
                value={form.selectedAccount}
                onChange={onAccountChange}
                options={accountOptions}
                placeholder="Select GitHub account..."
                searchPlaceholder="Search accounts..."
              />
              <FieldError id="service-account-error" className="text-xs">
                {errors.selectedAccount}
              </FieldError>
            </Field>
            <Field data-invalid={Boolean(errors.selectedRepo)}>
              <FieldLabel className="text-xs">Repository</FieldLabel>
              <SearchableSelect
                value={form.selectedRepo}
                onChange={onRepoChange}
                options={repoOptions}
                placeholder="Select repository..."
                searchPlaceholder="Search repository..."
              />
              <FieldError id="service-repo-error" className="text-xs">
                {errors.selectedRepo}
              </FieldError>
            </Field>
          </div>
          {branchField("Git Branch", "service")}
        </div>
      )}

      {form.type !== SERVICE_TYPE.IMAGE && form.sourceMode === "public_url" && (
        <div className="space-y-4">
          <Field data-invalid={Boolean(errors.publicGitUrl)}>
            <FieldLabel className="text-xs">Public Git URL</FieldLabel>
            <div className="relative">
              <Globe className="absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" />
              <Input
                required
                placeholder="https://github.com/owner/repository"
                value={form.publicGitUrl}
                onChange={(e) => onPublicUrlChange(e.target.value)}
                aria-invalid={Boolean(errors.publicGitUrl)}
                aria-describedby={
                  errors.publicGitUrl ? "service-git-url-error" : undefined
                }
                className="pl-8 font-mono text-xs"
              />
            </div>
            <FieldError id="service-git-url-error" className="text-xs">
              {errors.publicGitUrl}
            </FieldError>
          </Field>
          {branchField("Branch / Tag / Ref", "service-public")}
        </div>
      )}

      {form.type !== SERVICE_TYPE.IMAGE && form.sourceMode === "gitlab_ci" && (
        <div className="space-y-4">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-[2fr_1fr]">
            <Field data-invalid={Boolean(errors.gitlabProject)}>
              <FieldLabel className="text-xs">GitLab project path</FieldLabel>
              <div className="relative">
                <Workflow className="absolute top-2.5 left-2.5 size-3.5 text-muted-foreground" />
                <Input
                  required
                  placeholder="acme/partner-dashboard"
                  value={form.gitlabProject}
                  onChange={(e) => onGitlabProjectChange(e.target.value)}
                  aria-invalid={Boolean(errors.gitlabProject)}
                  aria-describedby={
                    errors.gitlabProject ? "service-gitlab-project-error" : undefined
                  }
                  className="pl-8 font-mono text-xs"
                />
              </div>
              <FieldError id="service-gitlab-project-error" className="text-xs">
                {errors.gitlabProject}
              </FieldError>
            </Field>
            <Field data-invalid={Boolean(errors.gitlabRegistry)}>
              <FieldLabel className="text-xs">Container registry</FieldLabel>
              <Input
                required
                placeholder="registry.gitlab.com"
                value={form.gitlabRegistry}
                onChange={(e) => {
                  set({ gitlabRegistry: e.target.value })
                  clearError("gitlabRegistry")
                }}
                aria-invalid={Boolean(errors.gitlabRegistry)}
                aria-describedby={
                  errors.gitlabRegistry ? "service-gitlab-registry-error" : undefined
                }
                className="font-mono text-xs"
              />
              <FieldError id="service-gitlab-registry-error" className="text-xs">
                {errors.gitlabRegistry}
              </FieldError>
            </Field>
          </div>
          {branchField("Deploy branch", "service-gitlab")}
          <div className="space-y-1.5 border border-border bg-muted/30 p-3 text-xs text-muted-foreground">
            <p>
              The pipeline builds the image, pushes it to{" "}
              <code className="font-mono text-foreground">
                {form.gitlabProject.trim()
                  ? gitlabImageRepository(form.gitlabRegistry || "registry.gitlab.com", form.gitlabProject)
                  : "<registry>/<group>/<project>"}
              </code>{" "}
              and calls this service&apos;s deploy hook with the new tag. GoPloy
              pulls and runs it; nothing is built on the nodes.
            </p>
            <p>
              After you create the service, this dialog shows the deploy URL,
              a one-time token and a ready{" "}
              <code className="font-mono text-foreground">.gitlab-ci.yml</code>.
              For a private registry, add its credentials under{" "}
              <Link
                href="/settings?tab=registries"
                className="font-medium text-primary underline-offset-2 hover:underline"
              >
                Docker Registries
              </Link>
              .
            </p>
          </div>
        </div>
      )}

      {form.type === SERVICE_TYPE.COMPOSE && form.sourceMode === "template" && (
        <div>
          <FieldLabel className="mb-2 block text-xs">
            Compose Stack Template
          </FieldLabel>
          <div className="grid max-h-72 grid-cols-1 gap-2 overflow-y-auto sm:grid-cols-3">
            {COMPOSE_TEMPLATES.map((tmpl) => (
              <button
                key={tmpl.id}
                type="button"
                aria-pressed={form.selectedComposeTemplate === tmpl.id}
                onClick={() => onTemplateChange(tmpl.id)}
                className={cn(
                  "flex flex-col border p-2.5 text-left transition-colors",
                  choiceClass(form.selectedComposeTemplate === tmpl.id)
                )}
              >
                <div className="text-xs font-semibold text-foreground">
                  {tmpl.title}
                </div>
                <div className="mt-1 line-clamp-2 text-xs text-muted-foreground">
                  {tmpl.description}
                </div>
              </button>
            ))}
          </div>
          <FieldError id="service-template-error" className="text-xs">
            {errors.selectedComposeTemplate}
          </FieldError>
          {template && (
            <div className="mt-3 space-y-1 text-xs text-muted-foreground">
              <p>{template.note}</p>
              {template.secrets.length > 0 && (
                <p>
                  New random values are filled in for{" "}
                  <span className="font-mono text-foreground">
                    {template.secrets.join(", ")}
                  </span>
                  . Find them under Advanced, Environment Variables.
                </p>
              )}
            </div>
          )}
          <Field className="mt-4" data-invalid={Boolean(errors.composeYaml)}>
            <FieldLabel className="text-xs">Compose File</FieldLabel>
            <span className="text-xs text-muted-foreground">
              This is what gets deployed. Edit it here before the first deploy.
            </span>
            <CodeEditor
              value={form.composeYaml}
              onChange={(value) => {
                set({ composeYaml: value })
                clearError("composeYaml")
              }}
              language="yaml"
              title="compose.yml"
              ariaLabel="Compose file"
              indentWithTab={false}
              minHeight="min-h-[200px]"
              maxHeight="max-h-[320px]"
            />
            <FieldError id="service-compose-yaml-error" className="text-xs">
              {errors.composeYaml}
            </FieldError>
          </Field>
        </div>
      )}
    </section>
  )
}
