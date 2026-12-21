import { apiGet, apiPut } from "@/lib/api";

/** The master taking every service's domains and forwarding them over the mesh. */
export interface GatewayStatus {
  enabled: boolean;
  /** Enabled, and the master is online and in the mesh, so traffic goes through it. */
  active: boolean;
  nodeId: string;
  nodeName: string;
  /** The address every service domain should point at. */
  address: string;
  /** Why an enabled gateway is not active. */
  reason?: string;
}

export function getGatewayStatus(): Promise<GatewayStatus> {
  return apiGet<GatewayStatus>("/gateway");
}

export function setGatewayEnabled(enabled: boolean): Promise<GatewayStatus> {
  return apiPut<GatewayStatus>("/gateway", { enabled });
}
