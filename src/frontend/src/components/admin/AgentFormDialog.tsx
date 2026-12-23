"use client";

import { useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { ChevronRight } from "lucide-react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle,
} from "@/components/ui/dialog";
import {
  Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";
import { Switch } from "@/components/ui/switch";
import { useAgentWebTools, useTutorAgents } from "@/hooks/useTutorAgents";
import {
  AGENT_SECTIONS, AGENT_VARIABLES, agentNameTaken, insertAt, previewPrompt, visibilityNote, type AgentScope, type AgentSection,
} from "@/lib/agents";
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
  web_search: z.boolean(),
  web_fetch: z.boolean(),
});
type Values = z.infer<typeof schema>;

const EMPTY: Values = {
  name: "", description: "", persona: "", approach: "", guardrails: "", response_style: "", web_search: false, web_fetch: false,
};

// The agent's web tools (AGENT-FIELDS, D-035): each works only while Admin
// Settings has it on, so the switch says so instead of doing nothing.
const WEB_TOOLS = [
  { key: "web_search", label: "Web search", note: "The tutor can look things up on the web.", off: "Turn on web search in Settings first." },
  { key: "web_fetch", label: "Web fetch", note: "The tutor can open a link and read the page.", off: "Turn on web fetch in Settings first." },
] as const;

const TEXTAREA =
  "w-full min-w-0 resize-y rounded-md border border-input bg-card px-3 py-2 text-sm leading-relaxed text-foreground transition-colors placeholder:text-muted-foreground read-only:bg-muted/40 aria-invalid:border-destructive-dot";

const ROWS: Record<AgentSection, number> = { persona: 3, approach: 4, guardrails: 3, response_style: 2 };

export type AgentFormMode = "create" | "edit" | "view";

interface AgentFormDialogProps {
  mode: AgentFormMode | null;
  /** Whose page: the admin's Shared agents or a teacher's Private ones. */
  scope?: AgentScope;
  agent: TutorAgent | null;
  onOpenChange: (open: boolean) => void;
}

function valuesOf(agent: TutorAgent | null): Values {
  if (!agent) return EMPTY;
  return {
    name: agent.name, description: agent.description ?? "", persona: agent.persona,
    approach: agent.approach, guardrails: agent.guardrails, response_style: agent.response_style,
    web_search: agent.web_search, web_fetch: agent.web_fetch,
  };
}

// Create, edit or view one agent. The body is keyed by mode and agent, so
// each opening starts from fresh values without a reset effect.
export function AgentFormDialog({ mode, agent, onOpenChange, scope = "admin" }: AgentFormDialogProps) {
  return (
    <Dialog open={mode !== null} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-[720px] p-5">
        {mode && (
          <AgentFormBody key={`${mode}-${agent?.id ?? "new"}`} mode={mode} agent={agent} scope={scope} close={() => onOpenChange(false)} />
        )}
      </DialogContent>
    </Dialog>
  );
}

// The variable chips insert into the section that last had focus, at its
// caret, so an admin never has to type the braces by hand.
function AgentFormBody({ mode, agent, scope, close }: {
  mode: AgentFormMode; agent: TutorAgent | null; scope: AgentScope; close: () => void;
}) {
  const { create, update } = useTutorAgents(scope);
  const readOnly = mode === "view";
  const form = useForm<Values>({ resolver: zodResolver(schema), defaultValues: valuesOf(agent) });
  const [showPrompt, setShowPrompt] = useState(false);
  const [focused, setFocused] = useState<AgentSection>("persona");
  const areas = useRef<Partial<Record<AgentSection, HTMLTextAreaElement | null>>>({});
  const mutation = mode === "edit" ? update : create;
  const webTools = useAgentWebTools(true);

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
    const done = {
      onSuccess: close,
      onError: (err: unknown) => {
        const taken = agentNameTaken(err);
        if (taken) form.setError("name", { message: taken });
      },
    };
    if (mode === "edit" && agent) update.mutate({ id: agent.id, data }, done);
    else create.mutate(data, done);
  };

  const title = mode === "create" ? "New tutor agent" : mode === "edit" ? "Edit tutor agent" : "View tutor agent";
  const sections = useWatch({ control: form.control, name: ["persona", "approach", "guardrails", "response_style"] });
  const visibility = visibilityNote(agent, scope);

  return (
    <Form {...form}>
      <form onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4" noValidate>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription className={agent ? undefined : "sr-only"}>
            {agent ? `ID ${agent.code}` : "Write the instructions the tutor follows."}
          </DialogDescription>
        </DialogHeader>

        <div className="flex flex-wrap gap-2.5">
        <FormField
          control={form.control}
          name="name"
          render={({ field }) => (
            <FormItem className="min-w-0 flex-[1_1_220px]">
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
            <FormItem className="min-w-0 flex-[2_1_320px]">
              <FormLabel>Short description</FormLabel>
              <FormControl><Input placeholder="Shown to teachers when they pick this agent" readOnly={readOnly} {...field} /></FormControl>
              <FormMessage />
            </FormItem>
          )}
        />
        </div>

        <p className="flex items-center gap-2 rounded-md border border-dashed border-input bg-background px-2.5 py-2 text-xs text-muted-foreground">
          <span className="shrink-0 font-mono text-[10px] tracking-[0.06em] uppercase">Added automatically</span>
          The class name, task title and task instructions are given to the tutor in every chat. You do not need to write them.
        </p>

        {AGENT_SECTIONS.map((s) => (
          <FormField
            key={s.key}
            control={form.control}
            name={s.key}
            render={({ field }) => (
              <FormItem>
                <div className="flex items-baseline justify-between gap-2">
                  <FormLabel>
                    {s.title}
                    {s.key === "persona" && !readOnly && <span className="text-destructive"> *</span>}
                  </FormLabel>
                  <FormDescription className="text-xs">{s.hint}</FormDescription>
                </div>
                <FormControl>
                  <textarea
                    {...field}
                    ref={(el) => {
                      field.ref(el);
                      areas.current[s.key] = el;
                    }}
                    rows={ROWS[s.key]}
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
            <span className="text-xs text-muted-foreground">Insert into the section you are editing:</span>
            {AGENT_VARIABLES.map((v) => (
              <button
                key={v}
                type="button"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => insertVariable(v)}
                className="rounded-sm bg-accent px-[7px] py-px font-mono text-2xs text-accent-foreground transition-colors hover:bg-accent-strong"
              >
                {v}
              </button>
            ))}
          </div>
        )}

        <fieldset className="flex flex-col gap-2 rounded-md border border-border px-3 py-2.5">
          <legend className="px-1 text-sm font-medium">Tools</legend>
          {WEB_TOOLS.map((t) => {
            const available = !!webTools.data?.[t.key === "web_search" ? "search" : "fetch"];
            return (
              <FormField
                key={t.key}
                control={form.control}
                name={t.key}
                render={({ field }) => (
                  <FormItem className="flex items-start justify-between gap-3 space-y-0">
                    <div className="flex flex-col gap-0.5">
                      <FormLabel>{t.label}</FormLabel>
                      <FormDescription className="text-xs">{available || readOnly ? t.note : t.off}</FormDescription>
                    </div>
                    <FormControl>
                      <Switch
                        checked={field.value}
                        onCheckedChange={field.onChange}
                        disabled={readOnly || !available}
                      />
                    </FormControl>
                  </FormItem>
                )}
              />
            );
          })}
        </fieldset>

        <div>
          <Button type="button" variant="link" className="h-auto gap-1.5 px-0 hover:no-underline" onClick={() => setShowPrompt((v) => !v)} aria-expanded={showPrompt}>
            <ChevronRight className={cn("size-3.5 transition-transform", showPrompt && "rotate-90")} aria-hidden />
            {showPrompt ? "Hide the full prompt" : "Preview the full prompt the tutor receives"}
          </Button>
          {showPrompt && (
            <pre
              data-testid="agent-prompt-preview"
              className="mt-1.5 max-h-[220px] overflow-auto rounded-md bg-code p-2.5 font-mono text-2xs leading-[1.55] wrap-anywhere whitespace-pre-wrap text-code-foreground"
            >
              {previewPrompt({ persona: sections[0], approach: sections[1], guardrails: sections[2], response_style: sections[3] })}
            </pre>
          )}
        </div>

        <p className="rounded-md bg-accent px-2.5 py-2 text-xs leading-normal text-accent-foreground">{visibility}</p>

        {mutation.error && !agentNameTaken(mutation.error) && (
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
