"use client";

import { useEffect, useId, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Check, Search } from "lucide-react";

import Link from "next/link";

import { Badge } from "@/components/ui/badge";
import { Input } from "@/components/ui/input";
import { useCurrentUser } from "@/hooks/useCurrentUser";
import { includesTerm } from "@/lib/catalog";
import { isAdmin } from "@/lib/roles";
import { cn } from "@/lib/utils";
import { agentService } from "@/services/agent.service";

interface AgentPickerProps {
  value: string | null;
  onChange: (id: string) => void;
  /** Pick the default agent once the list loads (a new task). Not a
   *  change by the user, so it goes to onPreselect when given. */
  preselectDefault?: boolean;
  onPreselect?: (id: string) => void;
  /** The task's agent when it is not one the user may pick now (kept as is). */
  currentName?: string;
  labelId?: string;
  /** The task's class: the list is what its owner may attach. */
  classId?: string;
}

// The task editor's searchable tutor-agent picker (PRD T-8): the agents the
// user may attach, default first, filtered by name or description. Each is
// tagged Shared or Private (the user's own, PRD T-15, D-025).
export function AgentPicker({ value, onChange, preselectDefault = false, onPreselect, currentName, labelId, classId }: AgentPickerProps) {
  const searchId = useId();
  const [term, setTerm] = useState("");
  const { data: agents, isLoading, isError } = useQuery({
    queryKey: classId ? ["usableAgents", { classId }] : ["usableAgents"],
    queryFn: () => agentService.usable(classId),
  });
  const { user } = useCurrentUser();
  const fallback = agents?.find((a) => a.is_default);

  useEffect(() => {
    if (preselectDefault && value === null && fallback) (onPreselect ?? onChange)(fallback.id);
  }, [preselectDefault, value, fallback, onChange, onPreselect]);

  if (isLoading) return <p className="text-sm text-muted-foreground">Loading agents...</p>;
  if (isError || !agents) return <p className="text-sm text-destructive">Agents could not be loaded.</p>;

  const shown = agents.filter((a) => includesTerm(term, a.name, a.description));
  const unknownCurrent = value !== null && !agents.some((a) => a.id === value);

  return (
    <div className="space-y-2">
      <div className="relative">
        <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden />
        <Input
          id={searchId}
          type="search"
          value={term}
          onChange={(e) => setTerm(e.target.value)}
          placeholder="Search agents"
          aria-label="Search agents"
          className="pl-8"
        />
      </div>
      <div role="radiogroup" aria-labelledby={labelId} className="max-h-44 overflow-y-auto rounded-md border border-border">
        {unknownCurrent && (
          <AgentOption checked name={currentName ?? "Current agent"} description="Kept from before; not one you can choose now." onSelect={() => {}} />
        )}
        {shown.map((a) => (
          <AgentOption
            key={a.id}
            checked={a.id === value}
            name={`${a.name}${a.is_default ? " (default)" : ""}`}
            tag={a.is_shared ? "Shared" : "Private"}
            description={a.description}
            onSelect={() => onChange(a.id)}
          />
        ))}
        {shown.length === 0 && <p className="px-3 py-2.5 text-sm text-muted-foreground">No agents match “{term}”.</p>}
      </div>
      {user && (
        <Link href={isAdmin(user) ? "/admin/agents" : "/agents"} className="text-xs font-semibold text-primary hover:underline">
          Manage tutor agents
        </Link>
      )}
    </div>
  );
}

function AgentOption({ checked, name, tag, description, onSelect }: {
  checked: boolean; name: string; tag?: "Shared" | "Private"; description: string | null; onSelect: () => void;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={checked}
      onClick={onSelect}
      className={cn(
        "flex w-full items-start gap-2.5 border-b border-border px-3 py-2 text-left last:border-b-0 hover:bg-muted/60 focus-visible:bg-muted/60 focus-visible:outline-none",
        checked && "bg-primary/5",
      )}
    >
      <span className={cn("mt-0.5 flex size-4 shrink-0 items-center justify-center rounded-full border", checked ? "border-primary bg-primary text-primary-foreground" : "border-input")}>
        {checked && <Check className="size-3" aria-hidden />}
      </span>
      <span className="min-w-0">
        <span className="flex items-center gap-1.5 text-sm font-medium text-foreground">
          {name}
          {tag && (
            <Badge variant={tag === "Shared" ? "success" : "neutral"} className="px-1.5 py-px text-2xs">{tag}</Badge>
          )}
        </span>
        {description && <span className="block truncate text-xs text-muted-foreground">{description}</span>}
      </span>
    </button>
  );
}
