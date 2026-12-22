"use client";

import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import dynamic from "next/dynamic";
import axios from "axios";
import { AlertCircle } from "lucide-react";

import { AgentPicker } from "@/components/tasks/AgentPicker";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { dayFromDue, dueFromDay } from "@/lib/catalog";
import { getErrorMessage } from "@/lib/errors";
import {
  checkTaskImage, hasInstructions, imageIds, imagePath, mapImageSources, MSG_NO_INSTRUCTIONS, toEditorHtml,
} from "@/lib/richText";
import { taskImageService } from "@/services/taskImage.service";

const InstructionsEditor = dynamic(() => import("@/components/tasks/InstructionsEditor"), {
  ssr: false,
  loading: () => <EditorPlaceholder text="Loading editor..." />,
});

function EditorPlaceholder({ text }: { text: string }) {
  return (
    <div className="flex h-40 items-center justify-center rounded-md border border-input text-sm text-muted-foreground">{text}</div>
  );
}

/** What the form saves: description is the stored HTML (/task-images/ srcs). */
export interface TaskEditorValues {
  title: string;
  description: string;
  due_date: string | null;
  agent_id: string;
}

export interface TaskEditorFormProps {
  classId: string;
  /** The task being edited; absent for a new task. */
  task?: { title: string; description: string | null; due_date: string | null; agent_id: string; agent_name?: string; updated_at?: string };
  onSubmit: (values: TaskEditorValues) => Promise<unknown>;
  onCancel: () => void;
  /** Tells the parent whether closing would lose changes. */
  onDirtyChange?: (dirty: boolean) => void;
  /** Where the editor's balloons render (inside a modal). */
  overlay?: HTMLElement;
  /** Fields only one caller has (the teacher page's status). */
  extra?: ReactNode;
  /** Set when an extra field changed. */
  extraDirty?: boolean;
  /** Loads the saved task again after a 409 edit conflict (PRD p.35, WP-13). */
  onReload?: () => Promise<unknown>;
}

/**
 * The task form (PRD T-8, TS-4): title, rich instructions with images,
 * optional due date (saved as 23:59 WIB, D-012) and a tutor agent. The
 * editor shows images by blob: URL (E-1); they are mapped back to their
 * stored path on save.
 */
export function TaskEditorForm({ classId, task, onSubmit, onCancel, onDirtyChange, overlay, extra, extraDirty = false, onReload }: TaskEditorFormProps) {
  const ids = { title: useId(), instructions: useId(), due: useId(), agent: useId() };
  const [title, setTitle] = useState(task?.title ?? "");
  const [titleTouched, setTitleTouched] = useState(false);
  const [html, setHtml] = useState<string | null>(null);
  const [due, setDue] = useState(dayFromDue(task?.due_date));
  const [agentId, setAgentId] = useState<string | null>(task?.agent_id ?? null);
  const [dirty, setDirty] = useState(false);
  const [imageError, setImageError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);
  // Someone else saved the task first: the user's text stays in the form
  // until they choose Reload.
  const [conflict, setConflict] = useState<string | null>(null);
  const [reloading, setReloading] = useState(false);
  const [saving, setSaving] = useState(false);

  // blob: URL -> stored path, for every image the editor knows.
  const blobs = useRef(new Map<string, string>());
  const pending = useRef(0);

  // Reported in the change handler itself, not from an effect: an effect
  // runs a render later, and an Escape pressed right after typing closed
  // the dialog without asking (E2E run).
  const markDirty = () => {
    setDirty(true);
    onDirtyChange?.(true);
  };
  useEffect(() => onDirtyChange?.(dirty || extraDirty), [dirty, extraDirty, onDirtyChange]);

  // Existing images are fetched with the session and shown as blob: URLs;
  // one that fails keeps its path (it is saved back unchanged).
  useEffect(() => {
    let live = true;
    const map = blobs.current;
    const stored = task?.description ?? null;
    (async () => {
      const toBlob = new Map<string, string>();
      await Promise.all(
        imageIds(stored).map(async (id) => {
          try {
            const url = URL.createObjectURL(await taskImageService.get(id));
            if (!live) return URL.revokeObjectURL(url);
            map.set(url, imagePath(id));
            toBlob.set(imagePath(id), url);
          } catch {
            /* shown as a broken image; saved unchanged */
          }
        }),
      );
      if (live) setHtml(mapImageSources(toEditorHtml(stored), (src) => toBlob.get(src)));
    })();
    return () => {
      live = false;
      map.forEach((_, url) => URL.revokeObjectURL(url));
      map.clear();
    };
  }, [task?.description]);

  const uploadImage = async (file: File, editorHtml: string): Promise<string> => {
    const done = countImages(editorHtml, blobs.current);
    const problem = checkTaskImage(file, done + pending.current);
    if (problem) {
      setImageError(problem);
      throw new Error(problem);
    }
    pending.current += 1;
    try {
      const img = await taskImageService.upload(classId, file);
      const url = URL.createObjectURL(file);
      blobs.current.set(url, img.url);
      setImageError(null);
      return url;
    } catch (e) {
      const msg = getErrorMessage(e, "The image could not be uploaded.");
      setImageError(msg);
      throw new Error(msg);
    } finally {
      pending.current -= 1;
    }
  };

  const titleOk = title.trim().length > 0;
  const instructionsOk = html !== null && hasInstructions(html);
  const canSubmit = titleOk && instructionsOk && agentId !== null && !saving;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const t = title.trim();
    if (t.length < 3 || t.length > 120) {
      setFormError("Title must be 3 to 120 characters.");
      return;
    }
    if (!html || !hasInstructions(html)) {
      setFormError(MSG_NO_INSTRUCTIONS);
      return;
    }
    if (!agentId) return;
    setFormError(null);
    setSaving(true);
    try {
      await onSubmit({
        title: t,
        description: mapImageSources(html, (src) => blobs.current.get(src)),
        due_date: dueFromDay(due),
        agent_id: agentId,
      });
      setDirty(false);
    } catch (err) {
      if (task && axios.isAxiosError(err) && err.response?.status === 409) {
        setConflict(getErrorMessage(err, "This task was changed by someone else."));
        return;
      }
      setFormError(getErrorMessage(err, task ? "The task could not be saved." : "The task could not be created."));
    } finally {
      setSaving(false);
    }
  };

  const change = <T,>(set: (v: T) => void) => (v: T) => {
    set(v);
    markDirty();
  };

  return (
    <form onSubmit={submit} className="flex min-h-0 flex-col gap-4" noValidate>
      <div className="space-y-1.5">
        <Label htmlFor={ids.title}>Title</Label>
        <Input
          id={ids.title}
          value={title}
          maxLength={120}
          onChange={(e) => change(setTitle)(e.target.value)}
          onBlur={() => setTitleTouched(true)}
          aria-invalid={titleTouched && !titleOk}
          aria-describedby={titleTouched && !titleOk ? `${ids.title}-err` : undefined}
          placeholder="e.g. Forces on a ramp"
        />
        {titleTouched && !titleOk && (
          <p id={`${ids.title}-err`} className="text-xs text-destructive">Enter a task title.</p>
        )}
      </div>

      <div className="space-y-1.5">
        <Label id={ids.instructions}>Instructions for students</Label>
        {html === null ? (
          <EditorPlaceholder text="Loading instructions..." />
        ) : (
          <InstructionsEditor
            initialHtml={html}
            label="Instructions for students"
            overlay={overlay}
            onChange={(next) => {
              setHtml(next);
              markDirty();
            }}
            uploadImage={uploadImage}
            onError={setImageError}
          />
        )}
        {imageError ? (
          <p role="alert" className="text-xs text-destructive">{imageError}</p>
        ) : (
          <p className="text-xs text-muted-foreground">Images: PNG, JPG or WebP, up to 5 MB each, at most 10.</p>
        )}
      </div>

      <div className="grid gap-4 sm:grid-cols-[200px_minmax(0,1fr)]">
        <div className="space-y-1.5">
          <Label htmlFor={ids.due}>Due date (optional)</Label>
          <Input id={ids.due} type="date" value={due} onChange={(e) => change(setDue)(e.target.value)} />
          <p className="text-xs text-muted-foreground">Due at 23:59 WIB.</p>
        </div>
        <div className="min-w-0 space-y-1.5">
          <Label id={ids.agent}>Tutor agent</Label>
          <AgentPicker
            value={agentId}
            onChange={(id) => {
              if (id !== agentId) change(setAgentId)(id);
            }}
            preselectDefault={!task}
            onPreselect={setAgentId}
            currentName={task?.agent_name}
            labelId={ids.agent}
            classId={classId}
          />
        </div>
      </div>

      {extra}

      {conflict && (
        <div role="alert" className="flex flex-wrap items-center gap-2 rounded-md border border-warning/30 bg-warning-soft px-3 py-2">
          <AlertCircle className="size-4 shrink-0 text-warning" aria-hidden />
          <p className="flex-1 text-sm text-warning">
            {conflict} Reload to see their version. Your changes stay here until you do, so you can copy them first.
          </p>
          {onReload && (
            <Button
              type="button"
              variant="secondary"
              disabled={reloading}
              onClick={async () => {
                setReloading(true);
                try {
                  await onReload();
                } finally {
                  setReloading(false);
                }
              }}
            >
              {reloading ? "Reloading..." : "Reload"}
            </Button>
          )}
        </div>
      )}

      {formError && (
        <div role="alert" className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2">
          <AlertCircle className="mt-0.5 size-4 shrink-0 text-destructive" aria-hidden />
          <p className="text-sm text-destructive">{formError}</p>
        </div>
      )}

      <div className="flex justify-end gap-2 pt-1">
        <Button type="button" variant="secondary" onClick={onCancel} disabled={saving}>Cancel</Button>
        <Button type="submit" disabled={!canSubmit}>
          {saving ? "Saving..." : task ? "Save changes" : "Create task"}
        </Button>
      </div>
    </form>
  );
}

/** Images in the editor that finished uploading (or were there already). */
function countImages(editorHtml: string, known: Map<string, string>): number {
  let n = 0;
  for (const m of editorHtml.matchAll(/<img\b[^>]*\bsrc="([^"]*)"/g)) {
    if (known.has(m[1]) || m[1].startsWith("/task-images/")) n++;
  }
  return n;
}
