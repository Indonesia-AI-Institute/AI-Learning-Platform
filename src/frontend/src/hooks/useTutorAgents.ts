"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { AgentScope } from "@/lib/agents";
import { agentService } from "@/services/agent.service";
import type { AgentInput } from "@/types/agent.types";

// Tutor-agent actions for the admin's page (Shared agents, /admin/agents)
// or a teacher's (their own Private agents, /agents). Each changes the
// lists and the task form's picker, which read the same agents, so all
// refresh both.
export function useTutorAgents(scope: AgentScope = "admin") {
  const queryClient = useQueryClient();
  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ["adminAgents"] });
    queryClient.invalidateQueries({ queryKey: ["usableAgents"] });
  };
  const teacher = scope === "teacher";

  const create = useMutation({
    mutationFn: (data: AgentInput) => (teacher ? agentService.createMine(data) : agentService.create(data)),
    onSuccess: refresh,
  });
  const update = useMutation({
    mutationFn: ({ id, data }: { id: string; data: AgentInput }) =>
      teacher ? agentService.updateMine(id, data) : agentService.update(id, data),
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: (id: string) => (teacher ? agentService.removeMine(id) : agentService.remove(id)),
    onSettled: refresh,
  });
  const makeDefault = useMutation({
    mutationFn: (id: string) => agentService.makeDefault(id),
    onSettled: refresh,
  });
  const duplicate = useMutation({
    mutationFn: (id: string) => (teacher ? agentService.duplicateMine(id) : agentService.duplicate(id)),
    onSuccess: refresh,
  });

  return { create, update, remove, makeDefault, duplicate };
}

/** Whether Admin Settings has each web tool on (D-035), for the agent form. */
export function useAgentWebTools(enabled: boolean) {
  return useQuery({ queryKey: ["agentWebTools"], queryFn: agentService.webTools, enabled });
}
