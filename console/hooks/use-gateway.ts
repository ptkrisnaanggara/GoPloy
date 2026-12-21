"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  getGatewayStatus,
  setGatewayEnabled,
  type GatewayStatus,
} from "@/services/gateway.service";

export const gatewayKeys = {
  status: ["gateway", "status"] as const,
};

export function useGatewayStatus() {
  return useQuery({
    queryKey: gatewayKeys.status,
    queryFn: getGatewayStatus,
    // The master joining the mesh flips the status on its own; check now and then.
    refetchInterval: 15_000,
  });
}

export function useSetGatewayEnabled() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (enabled: boolean) => setGatewayEnabled(enabled),
    onSuccess: (status: GatewayStatus) => {
      queryClient.setQueryData(gatewayKeys.status, status);
    },
  });
}
