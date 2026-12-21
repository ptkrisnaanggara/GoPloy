import { describe, expect, it } from "bun:test"

import {
  curlDeployCommand,
  gitlabCiTemplate,
  gitlabImageRepository,
  gitlabProjectProblem,
  registryHostProblem,
} from "../lib/ci-templates"
import { serviceSchema } from "../lib/create-service-schema"
import { sourceModeForType, sourceModesFor } from "../lib/create-service"
import { SERVICE_TYPE } from "../types/platform"

describe("GitLab CI/CD templates", () => {
  it("builds the image repository GitLab pushes to, lowercased", () => {
    expect(gitlabImageRepository("registry.gitlab.com", "Acme/Partner-Dashboard")).toBe(
      "registry.gitlab.com/acme/partner-dashboard"
    )
    expect(gitlabImageRepository("gitlab.example.com:5050/", "/team/app/")).toBe(
      "gitlab.example.com:5050/team/app"
    )
  })

  it("accepts group/project paths and rejects URLs", () => {
    expect(gitlabProjectProblem("acme/partner-dashboard")).toBeNull()
    expect(gitlabProjectProblem("acme/sub/app")).toBeNull()
    expect(gitlabProjectProblem("")).not.toBeNull()
    expect(gitlabProjectProblem("partner-dashboard")).not.toBeNull()
    expect(gitlabProjectProblem("https://gitlab.com/acme/app")).not.toBeNull()
    expect(registryHostProblem("registry.gitlab.com")).toBeNull()
    expect(registryHostProblem("gitlab.example.com:5050")).toBeNull()
    expect(registryHostProblem("https://registry.gitlab.com")).not.toBeNull()
  })

  it("the image pipeline builds, pushes and sends the new tag, never the token", () => {
    const yml = gitlabCiTemplate({ kind: "image", serviceName: "web", branch: "release" })
    expect(yml).toContain("stages: [build, deploy]")
    expect(yml).toContain('docker push "$IMAGE"')
    expect(yml).toContain('\\"image\\":\\"$IMAGE\\"')
    expect(yml).toContain('X-Goploy-Token: $GOPLOY_DEPLOY_TOKEN')
    expect(yml).toContain('$CI_COMMIT_BRANCH == "release"')
    expect(yml).not.toContain("gpdh_")
  })

  it("the git pipeline only calls the hook with the commit", () => {
    const yml = gitlabCiTemplate({ kind: "git", serviceName: "web", branch: "main" })
    expect(yml).toContain("stages: [deploy]")
    expect(yml).not.toContain("docker build")
    expect(yml).toContain('\\"commitHash\\":\\"$CI_COMMIT_SHA\\"')
  })

  it("the curl command reads the token from the environment", () => {
    const cmd = curlDeployCommand("https://console.example.com/api/v1/hooks/deploy/svc-1", "image")
    expect(cmd).toContain("'https://console.example.com/api/v1/hooks/deploy/svc-1'")
    expect(cmd).toContain("$GOPLOY_DEPLOY_TOKEN")
  })
})

describe("GitLab CI/CD source", () => {
  const base = {
    type: SERVICE_TYPE.DOCKERFILE,
    name: "partner-dashboard",
    slug: "partner-dashboard",
    description: "",
    sourceMode: "gitlab_ci",
    selectedAccount: "",
    selectedRepo: "",
    gitBranch: "main",
    publicGitUrl: "",
    gitlabProject: "acme/partner-dashboard",
    gitlabRegistry: "registry.gitlab.com",
    dockerImage: "",
    domainsInput: "",
    rootDirectory: "/",
    selectedComposeTemplate: "",
    targetNode: "node-1",
    cpuLimit: 1,
    cpuReservation: 0.25,
    memoryLimitMb: 1024,
    memoryReservationMb: 256,
    hostPort: "8080",
    containerPort: "8080",
    replicas: 1,
    restartPolicy: "unless-stopped",
    envVars: [],
  }
  const problems = (overrides: Record<string, unknown>) => {
    const r = serviceSchema.safeParse({ ...base, ...overrides })
    return r.success ? [] : r.error.issues.map((i) => String(i.path[0]))
  }

  it("is offered for applications only", () => {
    expect(sourceModesFor(SERVICE_TYPE.DOCKERFILE)).toContain("gitlab_ci")
    expect(sourceModesFor(SERVICE_TYPE.COMPOSE)).not.toContain("gitlab_ci")
    expect(sourceModeForType("gitlab_ci", SERVICE_TYPE.COMPOSE)).toBe("github")
  })

  it("needs a project path, a registry and a branch, not a GitHub repo", () => {
    expect(problems({})).toEqual([])
    expect(problems({ gitlabProject: "", gitlabRegistry: "", gitBranch: "" })).toEqual([
      "gitlabProject",
      "gitlabRegistry",
      "gitBranch",
    ])
  })
})
