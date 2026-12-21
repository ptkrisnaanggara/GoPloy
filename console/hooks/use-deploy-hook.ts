"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  disableDeployHook,
  getDeployHook,
  rotateDeployHook,
  type DeployHook,
} from "@/services/deploy-hook.service";

export const deployHookKeys = {
  detail: (serviceId: string) => ["deploy-hook", serviceId] as const,
};

export function useDeployHook(serviceId: string) {
  return useQuery({
    queryKey: deployHookKeys.detail(serviceId),
    queryFn: () => getDeployHook(serviceId),
    enabled: Boolean(serviceId),
  });
}

// The token is in the mutation result only; the cached hook never holds it.
function withoutToken(hook: DeployHook): DeployHook {
  const { token: _token, ...rest } = hook;
  return rest;
}

export function useRotateDeployHook(serviceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => rotateDeployHook(serviceId),
    onSuccess: (hook) => {
      queryClient.setQueryData(deployHookKeys.detail(serviceId), withoutToken(hook));
    },
  });
}

export function useDisableDeployHook(serviceId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => disableDeployHook(serviceId),
    onSuccess: (hook) => {
      queryClient.setQueryData(deployHookKeys.detail(serviceId), hook);
    },
  });
}
