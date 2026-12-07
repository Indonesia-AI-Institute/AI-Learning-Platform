"use client";

import { useEffect, useId } from "react";
import { useQuery } from "@tanstack/react-query";

import { Label } from "@/components/ui/label";
import {
  Select, SelectContent, SelectItem, SelectTrigger, SelectValue,
} from "@/components/ui/select";
import { agentService } from "@/services/agent.service";

interface TutorAgentSelectProps {
  /** The chosen agent's id; null follows the default agent. */
  value: string | null;
  onChange: (id: string) => void;
  /** Pick the default agent once the list loads (a new task). */
  preselectDefault?: boolean;
}

// The task form's tutor-agent picker: the agents the user may attach,
// default first. A task left on null shows the default it follows.
export function TutorAgentSelect({ value, onChange, preselectDefault = false }: TutorAgentSelectProps) {
  const id = useId();
  const { data: agents, isLoading, isError } = useQuery({
    queryKey: ["usableAgents"],
    queryFn: agentService.usable,
  });
  const fallback = agents?.find((a) => a.is_default);
  const shown = value ?? fallback?.id ?? "";
  const selected = agents?.find((a) => a.id === shown);

  useEffect(() => {
    if (preselectDefault && value === null && fallback) onChange(fallback.id);
  }, [preselectDefault, value, fallback, onChange]);

  return (
    <div className="space-y-2">
      <Label htmlFor={id}>Tutor agent</Label>
      {isError ? (
        <p className="text-sm text-muted-foreground">Agents could not be loaded; the task will use the default agent.</p>
      ) : isLoading ? (
        // Mounted only once the agents are here: a Radix Select that first
        // renders with an empty value keeps showing its placeholder when the
        // value arrives later (seen on the edit page with a cold cache).
        <div className="flex h-[34px] items-center rounded-md border border-input px-3 text-sm text-muted-foreground">
          Loading agents...
        </div>
      ) : (
        <Select value={shown} onValueChange={onChange}>
          <SelectTrigger id={id} className="w-full">
            <SelectValue placeholder="Choose an agent" />
          </SelectTrigger>
          <SelectContent>
            {agents?.map((a) => (
              <SelectItem key={a.id} value={a.id}>
                {a.name}{a.is_default ? " (default)" : ""}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
      <p className="text-xs text-muted-foreground">
        {selected?.description ?? "Decides how the AI tutor behaves in this task's chats."}
      </p>
    </div>
  );
}
