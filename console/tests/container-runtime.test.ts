import { describe, expect, it } from "bun:test"

import { effectiveDomainPort, lastExitLabel } from "@/lib/container"
import type { ProjectService } from "@/types/platform"

describe("lastExitLabel", () => {
  it("says so when the container never exited", () => {
    expect(
      lastExitLabel({ exitCode: 0, oomKilled: false, finishedAt: undefined })
    ).toBe("Never exited")
  })

  it("shows the exit code", () => {
    expect(
      lastExitLabel({
        exitCode: 1,
        oomKilled: false,
        finishedAt: "2026-12-21T10:00:00Z",
      })
    ).toBe("Exit 1")
  })

  it("does not call exit 137 an OOM kill unless Docker says so", () => {
    const base = { exitCode: 137, finishedAt: "2026-12-21T10:00:00Z" }
    expect(lastExitLabel({ ...base, oomKilled: false })).toBe("Exit 137")
    expect(lastExitLabel({ ...base, oomKilled: true })).toBe("Out of memory")
  })
})

describe("effectiveDomainPort", () => {
  const service = {
    slug: "web",
    composeContent: "",
    portMappings: [{ host: 0, container: 8080, protocol: "tcp" }],
  } as unknown as ProjectService

  it("follows the service's port unless the domain has its own", () => {
    expect(effectiveDomainPort(service, { targetPort: 0 })).toBe(8080)
    expect(effectiveDomainPort(service, { targetPort: 3000 })).toBe(3000)
  })

  it("uses 80 for a Compose route without a port", () => {
    const stack = { ...service, composeContent: "services: {}" }
    expect(effectiveDomainPort(stack, { targetPort: 0 })).toBe(80)
  })

  it("follows the only port the targeted compose service declares", () => {
    const stack = {
      ...service,
      composeContent: "services: {}",
      containers: [
        { name: "db", ports: [] },
        { name: "web", isMain: true, ports: [{ port: 3001, protocol: "tcp" }] },
      ],
    } as unknown as ProjectService
    expect(
      effectiveDomainPort(stack, { targetPort: 0, targetService: "web" })
    ).toBe(3001)
    expect(
      effectiveDomainPort(stack, { targetPort: 0, targetService: "db" })
    ).toBe(80)
  })
})
