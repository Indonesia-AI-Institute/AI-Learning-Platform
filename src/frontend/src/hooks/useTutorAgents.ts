"use client";

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { agentService } from "@/services/agent.service";
import type { AgentInput } from "@/types/agent.types";

// The admin's tutor-agent actions. Each changes the list (and the task
// form's picker, which reads the same agents), so all refresh both.
export function useTutorAgents() {
  const queryClient = useQueryClient();
  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ["adminAgents"] });
    queryClient.invalidateQueries({ queryKey: ["usableAgents"] });
  };

  const create = useMutation({
    mutationFn: (data: AgentInput) => agentService.create(data),
    onSuccess: refresh,
  });
  const update = useMutation({
    mutationFn: ({ id, data }: { id: string; data: AgentInput }) => agentService.update(id, data),
    onSuccess: refresh,
  });
  const remove = useMutation({
    mutationFn: (id: string) => agentService.remove(id),
    onSettled: refresh,
  });
  const makeDefault = useMutation({
    mutationFn: (id: string) => agentService.makeDefault(id),
    onSettled: refresh,
  });
  const duplicate = useMutation({
    mutationFn: (id: string) => agentService.duplicate(id),
    onSuccess: refresh,
  });

  return { create, update, remove, makeDefault, duplicate };
}
