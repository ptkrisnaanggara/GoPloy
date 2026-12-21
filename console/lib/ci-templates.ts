// Pipeline templates that deploy a service through its deploy hook. The token
// never appears in a template: pipelines read it from a masked CI/CD variable.

export const DEFAULT_GITLAB_REGISTRY = "registry.gitlab.com"

export const DEPLOY_HOOK_URL_VARIABLE = "GOPLOY_DEPLOY_URL"
export const DEPLOY_HOOK_TOKEN_VARIABLE = "GOPLOY_DEPLOY_TOKEN"

/** "group/subgroup/project": what GitLab shows under the project name. */
export function gitlabProjectProblem(value: string): string | null {
  const v = value.trim()
  if (!v) return "GitLab project path is required."
  if (/^https?:\/\//i.test(v) || v.endsWith(".git")) {
    return "Enter the path only, for example acme/partner-dashboard."
  }
  if (!/^[A-Za-z0-9][A-Za-z0-9._-]*(\/[A-Za-z0-9][A-Za-z0-9._-]*)+$/.test(v)) {
    return "Use group/project, for example acme/partner-dashboard."
  }
  return null
}

export function registryHostProblem(value: string): string | null {
  const v = value.trim()
  if (!v) return "Registry host is required."
  if (!/^[A-Za-z0-9.-]+(:\d{1,5})?$/.test(v)) {
    return "Enter a host such as registry.gitlab.com, without https://."
  }
  return null
}

/** The image repository GitLab CI pushes to: $CI_REGISTRY_IMAGE. GitLab lowercases it. */
export function gitlabImageRepository(registry: string, project: string): string {
  return `${registry.trim().replace(/\/+$/, "")}/${project.trim().replace(/^\/+|\/+$/g, "")}`.toLowerCase()
}

export type PipelineKind = "image" | "git"

export interface GitLabCiOptions {
  /** "image": the pipeline builds and pushes the image; "git": GoPloy builds from the repository. */
  kind: PipelineKind
  serviceName: string
  branch: string
  /** Shown in the header comment so the operator knows what the variable holds. */
  hookUrl?: string
}

// The commit title can hold quotes and backslashes; escape them for the JSON body.
const JSON_TITLE = `TITLE=$(printf '%s' "$CI_COMMIT_TITLE" | sed 's/\\\\/\\\\\\\\/g; s/"/\\\\"/g')`

function deployJob(body: string, branch: string, needsBuild: boolean): string {
  return [
    "deploy:",
    "  stage: deploy",
    "  image: alpine:3.20",
    ...(needsBuild ? ["  needs: [build]"] : []),
    "  script:",
    "    - apk add --no-cache curl",
    `    - ${JSON_TITLE}`,
    "    - >",
    `      curl --fail-with-body -sS -X POST "$${DEPLOY_HOOK_URL_VARIABLE}"`,
    `      -H "X-Goploy-Token: $${DEPLOY_HOOK_TOKEN_VARIABLE}"`,
    '      -H "Content-Type: application/json"',
    `      -d "${body}"`,
    "  rules:",
    `    - if: $CI_COMMIT_BRANCH == "${branch}"`,
  ].join("\n")
}

/** A complete .gitlab-ci.yml for one service. */
export function gitlabCiTemplate(opts: GitLabCiOptions): string {
  const branch = opts.branch.trim() || "main"
  const header = [
    `# Deploys ${opts.serviceName} to GoPloy on every push to ${branch}.`,
    "# Add two CI/CD variables (Settings > CI/CD > Variables):",
    `#   ${DEPLOY_HOOK_URL_VARIABLE}    ${opts.hookUrl ?? "the deploy hook URL from GoPloy"}`,
    `#   ${DEPLOY_HOOK_TOKEN_VARIABLE}  the deploy hook token (Masked, Protected)`,
  ]

  if (opts.kind === "git") {
    return [
      ...header,
      "# GoPloy clones the repository at this commit and builds it.",
      "",
      "stages: [deploy]",
      "",
      deployJob(
        '{\\"commitHash\\":\\"$CI_COMMIT_SHA\\",\\"branch\\":\\"$CI_COMMIT_BRANCH\\",\\"message\\":\\"$TITLE\\",\\"source\\":\\"gitlab-ci\\"}',
        branch,
        false
      ),
      "",
    ].join("\n")
  }

  return [
    ...header,
    "# The build job pushes the image to this project's Container Registry;",
    "# GoPloy pulls it with the registry credentials saved under Settings > Docker Registries.",
    "",
    "stages: [build, deploy]",
    "",
    "variables:",
    "  IMAGE: $CI_REGISTRY_IMAGE:$CI_COMMIT_SHORT_SHA",
    "",
    "build:",
    "  stage: build",
    "  image: docker:27",
    "  services: [docker:27-dind]",
    "  script:",
    '    - echo "$CI_REGISTRY_PASSWORD" | docker login -u "$CI_REGISTRY_USER" --password-stdin "$CI_REGISTRY"',
    '    - docker build -t "$IMAGE" .',
    '    - docker push "$IMAGE"',
    "  rules:",
    `    - if: $CI_COMMIT_BRANCH == "${branch}"`,
    "",
    deployJob(
      '{\\"image\\":\\"$IMAGE\\",\\"message\\":\\"$TITLE\\",\\"source\\":\\"gitlab-ci\\"}',
      branch,
      true
    ),
    "",
  ].join("\n")
}

/** The same call as a one-off shell command, for any other CI system. */
export function curlDeployCommand(hookUrl: string, kind: PipelineKind): string {
  const body =
    kind === "image"
      ? `{"image":"<registry>/<repository>:<tag>","source":"ci"}`
      : `{"commitHash":"<sha>","source":"ci"}`
  return [
    `curl --fail-with-body -sS -X POST '${hookUrl}' \\`,
    `  -H "X-Goploy-Token: $${DEPLOY_HOOK_TOKEN_VARIABLE}" \\`,
    `  -H 'Content-Type: application/json' \\`,
    `  -d '${body}'`,
  ].join("\n")
}
