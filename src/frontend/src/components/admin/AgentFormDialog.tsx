"use client";

import { useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Info } from "lucide-react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import {
  Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import { useTutorAgents } from "@/hooks/useTutorAgents";
import { AGENT_SECTIONS, AGENT_VARIABLES, insertAt, previewPrompt, type AgentSection } from "@/lib/agents";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import type { TutorAgent } from "@/types/agent.types";

// Limits match the API's (handler/requests.go: parseAgentInput).
const SECTION_MAX = 4000;
const schema = z.object({
  name: z.string().trim().min(1, "Enter an agent name.").max(120),
  description: z.string().trim().max(300),
  persona: z.string().trim().min(1, "Describe the persona.").max(SECTION_MAX),
  approach: z.string().trim().max(SECTION_MAX),
  guardrails: z.string().trim().max(SECTION_MAX),
  response_style: z.string().trim().max(SECTION_MAX),
});
type Values = z.infer<typeof schema>;

const EMPTY: Values = { name: "", description: "", persona: "", approach: "", guardrails: "", response_style: "" };

const TEXTAREA =
  "w-full min-w-0 resize-y rounded-md border border-input bg-card px-3 py-2 text-sm leading-relaxed text-foreground transition-colors placeholder:text-muted-foreground read-only:bg-muted/40 aria-invalid:border-destructive-dot";

export type AgentFormMode = "create" | "edit" | "view";

interface AgentFormDialogProps {
  mode: AgentFormMode | null;
  agent: TutorAgent | null;
  onOpenChange: (open: boolean) => void;
}

function valuesOf(agent: TutorAgent | null): Values {
  if (!agent) return EMPTY;
  return {
    name: agent.name, description: agent.description ?? "", persona: agent.persona,
    approach: agent.approach, guardrails: agent.guardrails, response_style: agent.response_style,
  };
}

// Create, edit or view one agent. The body is keyed by mode and agent, so
// each opening starts from fresh values without a reset effect.
export function AgentFormDialog({ mode, agent, onOpenChange }: AgentFormDialogProps) {
  return (
    <Dialog open={mode !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[640px] p-5">
        {mode && (
          <AgentFormBody key={`${mode}-${agent?.id ?? "new"}`} mode={mode} agent={agent} close={() => onOpenChange(false)} />
        )}
      </DialogContent>
    </Dialog>
  );
}

// The variable chips insert into the section that last had focus, at its
// caret, so an admin never has to type the braces by hand.
function AgentFormBody({ mode, agent, close }: { mode: AgentFormMode; agent: TutorAgent | null; close: () => void }) {
  const { create, update } = useTutorAgents();
  const readOnly = mode === "view";
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: valuesOf(agent) });
  const [showPrompt, setShowPrompt] = useState(false);
  const [focused, setFocused] = useState<AgentSection>("persona");
  const areas = useRef<Partial<Record<AgentSection, HTMLTextAreaElement | null>>>({});
  const mutation = mode === "edit" ? update : create;

  const insertVariable = (variable: string) => {
    const el = areas.current[focused];
    const current = form.getValues(focused);
    const { value, caret } = insertAt(current, variable, el?.selectionStart ?? current.length, el?.selectionEnd ?? current.length);
    form.setValue(focused, value, { shouldDirty: true });
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(caret, caret);
    });
  };

  const onSubmit = (values: Values) => {
    const data = { ...values, description: values.description || null };
    const done = { onSuccess: close };
    if (mode === "edit" && agent) update.mutate({ id: agent.id, data }, done);
    else create.mutate(data, done);
  };

  const title = mode === "create" ? "New tutor agent" : mode === "edit" ? "Edit tutor agent" : "View tutor agent";
  const sections = useWatch({ control: form.control, name: ["persona", "approach", "guardrails", "response_style"] });
  const visibility = !agent || agent.is_shared
    ? "Agents you create are shared: all teachers can see and use them, but only admins can edit them."
    : `Created by ${agent.owner_name ?? "a teacher"} and private to them. As an admin you can edit or delete it, or make it the default from its card to share it with all teachers.`;

  return (
    <Form {...form}>
      <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>
            {agent ? `${agent.code} · ${visibility}` : visibility}
          </DialogDescription>
        </DialogHeader>

        <FormField
          control={form.control}
          name="name"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Agent name</FormLabel>
              <FormControl><Input placeholder="For example: Socratic tutor" readOnly={readOnly} {...field} /></FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        <FormField
          control={form.control}
          name="description"
          render={({ field }) => (
            <FormItem>
              <FormLabel>Short description</FormLabel>
              <FormControl><Input placeholder="Shown to teachers when they pick this agent" readOnly={readOnly} {...field} /></FormControl>
              <FormMessage />
            </FormItem>
          )}
        />

        <div className="flex gap-2.5 rounded-lg border border-border bg-muted/40 p-3 text-ink-subtle">
          <Info className="mt-0.5 size-4 shrink-0" aria-hidden />
          <p>
            <span className="font-semibold text-foreground">Added automatically. </span>
            The course name, task title and task instructions are given to the tutor in every chat. You do not need to write them.
          </p>
        </div>

        {AGENT_SECTIONS.map((s) => (
          <FormField
            key={s.key}
            control={form.control}
            name={s.key}
            render={({ field }) => (
              <FormItem>
                <FormLabel>
                  {s.title}
                  {s.key === "persona" && !readOnly && <span className="text-destructive"> *</span>}
                </FormLabel>
                <FormDescription>{s.hint}</FormDescription>
                <FormControl>
                  <textarea
                    {...field}
                    ref={(el) => {
                      field.ref(el);
                      areas.current[s.key] = el;
                    }}
                    rows={s.key === "persona" ? 4 : 3}
                    readOnly={readOnly}
                    onFocus={() => setFocused(s.key)}
                    className={cn(TEXTAREA, !readOnly && focused === s.key && "border-primary")}
                  />
                </FormControl>
                <FormMessage />
              </FormItem>
            )}
          />
        ))}

        {!readOnly && (
          <div className="flex flex-wrap items-center gap-1.5 text-ink-subtle">
            <span>Insert into the section you are editing:</span>
            {AGENT_VARIABLES.map((v) => (
              <button
                key={v}
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => insertVariable(v)}
                className="rounded-sm bg-neutral-soft px-2 py-0.5 font-mono text-2xs text-foreground transition-colors hover:bg-accent"
              >
                {v}
              </button>
            ))}
          </div>
        )}

        <div>
          <Button type="button" variant="link" className="h-auto px-0" onClick={() => setShowPrompt((v) => !v)} aria-expanded={showPrompt}>
            {showPrompt ? "Hide the full prompt" : "Preview the full prompt the tutor receives"}
          </Button>
          {showPrompt && (
            <pre
              data-testid="agent-prompt-preview"
              className="mt-2 max-h-72 overflow-auto rounded-lg border border-border bg-muted/40 p-3 font-mono text-2xs whitespace-pre-wrap text-ink-body"
            >
              {previewPrompt({ persona: sections[0], approach: sections[1], guardrails: sections[2], response_style: sections[3] })}
            </pre>
          )}
        </div>

        {mutation.error && (
          <Alert variant="error">{getErrorMessage(mutation.error, "The agent could not be saved.")}</Alert>
        )}
        <div className="mt-1 flex justify-end gap-2">
          <Button type="button" variant="secondary" onClick={close}>
            {readOnly ? "Close" : "Cancel"}
          </Button>
          {!readOnly && (
            <Button type="submit" disabled={mutation.isPending}>
              {mutation.isPending ? "Saving..." : mode === "edit" ? "Save changes" : "Create agent"}
            </Button>
          )}
        </div>
      </form>
    </Form>
  );
}
