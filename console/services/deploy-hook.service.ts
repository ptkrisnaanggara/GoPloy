import { apiDelete, apiGet, apiPost } from "@/lib/api";

/** A service's deploy hook: the URL a CI pipeline posts to and its token state. */
export interface DeployHook {
  enabled: boolean;
  url: string;
  path: string;
  /** Only right after a rotation; the server keeps a hash. */
  token?: string;
  tokenPrefix?: string;
  createdAt?: string;
  lastUsedAt?: string;
}

const hookPath = (serviceId: string) =>
  `/services/${encodeURIComponent(serviceId)}/deploy-hook`;

export function getDeployHook(serviceId: string): Promise<DeployHook> {
  return apiGet<DeployHook>(hookPath(serviceId));
}

/** Issues a new token and invalidates the previous one. */
export function rotateDeployHook(serviceId: string): Promise<DeployHook> {
  return apiPost<DeployHook>(hookPath(serviceId));
}

export function disableDeployHook(serviceId: string): Promise<DeployHook> {
  return apiDelete<DeployHook>(hookPath(serviceId));
}
