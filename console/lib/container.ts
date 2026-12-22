import type {
  ProjectService,
  ServiceContainer,
  ServiceDomain,
  ContainerRuntime,
} from "@/types/platform"

export function getServiceContainers(
  service: ProjectService
): ServiceContainer[] {
  if (service.containers?.length) return service.containers

  return [
    {
      name: `goploy-app-${service.slug}`,
      isMain: true,
      ports: service.portMappings.map((mapping) => ({
        port: mapping.container,
        protocol: mapping.protocol,
      })),
    },
  ]
}

export function getMainContainer(
  service: ProjectService
): ServiceContainer | undefined {
  const containers = getServiceContainers(service)
  return containers.find((container) => container.isMain) ?? containers[0]
}

export function resolveDomainContainer(
  service: ProjectService,
  domain: Pick<ServiceDomain, "targetContainer" | "targetPort">
): ServiceContainer | undefined {
  const containers = getServiceContainers(service)

  return (
    containers.find((container) => container.name === domain.targetContainer) ??
    containers.find((container) =>
      container.ports.some((port) => port.port === domain.targetPort)
    ) ??
    getMainContainer(service)
  )
}

/**
 * The port a domain reaches. Port 0 follows the service's own port. In a stack that is the only
 * port the targeted compose service declares, else 80, like the server's BuildComposeRoutes.
 */
export function effectiveDomainPort(
  service: ProjectService,
  domain: Pick<ServiceDomain, "targetPort" | "targetService">
): number {
  if (domain.targetPort) return domain.targetPort
  if (service.composeContent) {
    const ports =
      service.containers?.find((c) => c.name === domain.targetService)?.ports ??
      []
    return ports.length === 1 ? ports[0].port : 80
  }
  return getMainContainer(service)?.ports[0]?.port ?? 80
}

/** How a container's last run ended; Docker's OOM flag decides, exit 137 alone proves nothing. */
export function lastExitLabel(
  c: Pick<ContainerRuntime, "exitCode" | "finishedAt" | "oomKilled">
): string {
  if (!c.finishedAt) return "Never exited"
  return c.oomKilled ? "Out of memory" : `Exit ${c.exitCode}`
}
