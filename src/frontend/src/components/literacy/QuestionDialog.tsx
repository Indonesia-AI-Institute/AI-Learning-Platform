"use client";

import { useEffect, useId, useRef, useState } from "react";
import dynamic from "next/dynamic";
import { Info } from "lucide-react";

import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { SegmentedControl } from "@/components/ui/segmented-control";
import { useBankQuestion, useQuestionMutations } from "@/hooks/useLiteracy";
import { getErrorMessage } from "@/lib/errors";
import {
  checkDraft, defaultPoints, EDIT_NOTE, emptyDraft, MAX_OPTION, MAX_RUBRIC, MAX_TITLE, OPTION_LETTERS, QUESTION_TYPES,
  toInput, type DraftErrors, type QuestionDraft,
} from "@/lib/literacyBank";
import {
  checkTaskImage, imageIds, literacyImagePath, mapImageSources, MAX_QUESTION_IMAGES, MSG_QUESTION_IMAGES,
  MSG_TOO_MANY_IMAGES,
} from "@/lib/richText";
import { cn } from "@/lib/utils";
import { literacyService } from "@/services/literacy.service";
import type { LiteracyQuestion, LiteracyQuestionType } from "@/types/literacy.types";

const InstructionsEditor = dynamic(() => import("@/components/tasks/InstructionsEditor"), {
  ssr: false,
  loading: () => <EditorPlaceholder text="Loading editor..." />,
});

function EditorPlaceholder({ text }: { text: string }) {
  return (
    <div className="flex h-40 items-center justify-center rounded-md border border-input text-sm text-muted-foreground">{text}</div>
  );
}

function FieldError({ id, message }: { id: string; message?: string }) {
  return message ? <p id={id} className="text-xs text-destructive">{message}</p> : null;
}

function draftOf(q: LiteracyQuestion): QuestionDraft {
  return {
    title: q.title,
    type: q.type,
    prompt: q.prompt,
    points: String(q.max_score),
    options: q.type === "MCQ" ? [0, 1, 2, 3].map((i) => q.options[i] ?? "") : ["", "", "", ""],
    correct: q.correct_index,
    rubric: q.rubric ?? "",
  };
}

/**
 * The question form (Admin-Literacy design, D-026): title, the text in
 * CKEditor with block quotes, tables and images (alt text required), the
 * type (fixed once saved), points, and the four options with the correct
 * one or the AI grading prompt. Images show by blob: URL in the editor and
 * are mapped back to /literacy-images/<id> on save.
 */
function QuestionForm({ question, overlay, onDirtyChange, onCancel, onSaved }: {
  question: LiteracyQuestion | null;
  overlay: HTMLElement;
  onDirtyChange: (dirty: boolean) => void;
  onCancel: () => void;
  onSaved: () => void;
}) {
  const ids = { title: useId(), text: useId(), type: useId(), points: useId(), options: useId(), rubric: useId() };
  const [draft, setDraft] = useState<QuestionDraft>(() => (question ? draftOf(question) : emptyDraft()));
  const [editorHtml, setEditorHtml] = useState<string | null>(null);
  const [errors, setErrors] = useState<DraftErrors>({});
  const [tried, setTried] = useState(false);
  const [imageError, setImageError] = useState<string | null>(null);
  const [saveError, setSaveError] = useState<unknown>(null);
  const { create, update } = useQuestionMutations();
  const saving = create.isPending || update.isPending;

  const blobs = useRef(new Map<string, string>());
  const pending = useRef(0);

  // Existing images are fetched with the session and shown as blob: URLs;
  // one that fails keeps its path and is saved back unchanged.
  useEffect(() => {
    let live = true;
    const map = blobs.current;
    const stored = question?.prompt ?? "";
    (async () => {
      const toBlob = new Map<string, string>();
      await Promise.all(
        imageIds(stored, "literacy").map(async (id) => {
          try {
            const url = URL.createObjectURL(await literacyService.image(id));
            if (!live) return URL.revokeObjectURL(url);
            map.set(url, literacyImagePath(id));
            toBlob.set(literacyImagePath(id), url);
          } catch {
            /* shown as a broken image; saved unchanged */
          }
        }),
      );
      if (live) setEditorHtml(mapImageSources(stored, (src) => toBlob.get(src)));
    })();
    return () => {
      live = false;
      map.forEach((_, url) => URL.revokeObjectURL(url));
      map.clear();
    };
  }, [question?.prompt]);

  const set = (patch: Partial<QuestionDraft>) => {
    const next = { ...draft, ...patch };
    setDraft(next);
    if (tried) setErrors(checkDraft(next));
    onDirtyChange(true);
  };

  const uploadImage = async (file: File, html: string): Promise<string> => {
    const done = countImages(html, blobs.current);
    let problem = checkTaskImage(file, done + pending.current);
    if (problem === MSG_TOO_MANY_IMAGES) problem = MSG_QUESTION_IMAGES;
    if (problem) {
      setImageError(problem);
      throw new Error(problem);
    }
    pending.current += 1;
    try {
      const img = await literacyService.uploadImage(file);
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

  const changeType = (type: LiteracyQuestionType) => {
    if (type === draft.type) return;
    // Points follow the type until the admin sets them.
    const points = draft.points === String(defaultPoints(draft.type)) ? String(defaultPoints(type)) : draft.points;
    set({ type, points });
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setTried(true);
    const found = checkDraft(draft);
    setErrors(found);
    if (Object.keys(found).length > 0) return;
    setSaveError(null);
    const data = toInput({ ...draft, prompt: mapImageSources(draft.prompt, (src) => blobs.current.get(src)) });
    try {
      if (question) await update.mutateAsync({ id: question.id, data });
      else await create.mutateAsync(data);
      onSaved();
    } catch (err) {
      setSaveError(err);
    }
  };

  const errId = (k: keyof typeof ids) => `${ids[k]}-err`;

  return (
    <form onSubmit={submit} className="flex min-h-0 flex-col gap-4" noValidate>
      <div className="space-y-1.5">
        <Label htmlFor={ids.title}>Title</Label>
        <Input
          id={ids.title}
          value={draft.title}
          maxLength={MAX_TITLE}
          placeholder="e.g. Main idea of a news article"
          aria-invalid={!!errors.title}
          aria-describedby={errors.title ? errId("title") : undefined}
          onChange={(e) => set({ title: e.target.value })}
        />
        <p className="text-xs text-muted-foreground">Only admins see the title. Students see the question below.</p>
        <FieldError id={errId("title")} message={errors.title} />
      </div>

      <div className="space-y-1.5">
        <Label id={ids.text}>Question</Label>
        {editorHtml === null ? (
          <EditorPlaceholder text="Loading question..." />
        ) : (
          <InstructionsEditor
            variant="literacy"
            label="Question"
            initialHtml={editorHtml}
            overlay={overlay}
            onChange={(html) => set({ prompt: html })}
            uploadImage={uploadImage}
            onError={setImageError}
          />
        )}
        {imageError ? (
          <p role="alert" className="text-xs text-destructive">{imageError}</p>
        ) : (
          <p className="text-xs text-muted-foreground">
            Images: PNG, JPG or WebP, up to 5 MB each, at most {MAX_QUESTION_IMAGES}. Every image needs alt text.
          </p>
        )}
        <FieldError id={errId("text")} message={errors.prompt} />
      </div>

      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_140px]">
        <div className="space-y-1.5">
          <Label id={ids.type}>Question type</Label>
          <SegmentedControl
            labelledBy={ids.type}
            value={draft.type}
            options={QUESTION_TYPES}
            onValueChange={changeType}
            disabled={!!question}
          />
          {question && <p className="text-xs text-muted-foreground">The type cannot be changed after the question is created.</p>}
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={ids.points}>Points</Label>
          <Input
            id={ids.points}
            inputMode="numeric"
            value={draft.points}
            aria-invalid={!!errors.points}
            aria-describedby={errors.points ? errId("points") : undefined}
            onChange={(e) => set({ points: e.target.value })}
          />
        </div>
      </div>
      <FieldError id={errId("points")} message={errors.points} />

      {draft.type === "MCQ" ? (
        <fieldset className="space-y-2" aria-describedby={errors.options || errors.correct ? errId("options") : undefined}>
          <legend className="text-sm font-medium">Answer options</legend>
          <p className="text-xs text-muted-foreground">Select the correct one. Students see the options in this order.</p>
          {OPTION_LETTERS.map((letter, i) => (
            <div
              key={letter}
              className={cn(
                "flex items-center gap-2 rounded-md border border-input px-2.5 py-1.5",
                draft.correct === i && "border-success bg-success-soft",
              )}
            >
              <input
                type="radio"
                name={`${ids.options}-correct`}
                aria-label={`Option ${letter} is correct`}
                checked={draft.correct === i}
                onChange={() => set({ correct: i })}
                className="size-4 accent-[var(--color-success)]"
              />
              <span className="w-4 font-semibold text-muted-foreground">{letter}</span>
              <Input
                aria-label={`Option ${letter}`}
                value={draft.options[i]}
                maxLength={MAX_OPTION}
                className="h-8 border-0 bg-transparent px-1 shadow-none focus-visible:ring-1"
                onChange={(e) => set({ options: draft.options.map((o, j) => (j === i ? e.target.value : o)) })}
              />
            </div>
          ))}
          <FieldError id={errId("options")} message={errors.options ?? errors.correct} />
        </fieldset>
      ) : (
        <div className="space-y-1.5">
          <Label htmlFor={ids.rubric}>AI grading prompt</Label>
          <textarea
            id={ids.rubric}
            rows={5}
            maxLength={MAX_RUBRIC}
            value={draft.rubric}
            placeholder="What a full answer contains, and how to award partial points."
            aria-invalid={!!errors.rubric}
            aria-describedby={errors.rubric ? errId("rubric") : undefined}
            onChange={(e) => set({ rubric: e.target.value })}
            className="w-full rounded-md border border-input bg-transparent px-3 py-2 text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 aria-invalid:border-destructive"
          />
          <p className="text-xs text-muted-foreground">The AI grades each essay against this. Students never see it.</p>
          <FieldError id={errId("rubric")} message={errors.rubric} />
        </div>
      )}

      {question && (
        <div role="note" className="flex items-start gap-2 rounded-md bg-sidebar px-3 py-2 text-xs text-ink-body">
          <Info className="mt-px size-3.5 shrink-0 text-primary" aria-hidden />
          {EDIT_NOTE}
        </div>
      )}

      {saveError ? <Alert variant="error">{getErrorMessage(saveError, "The question could not be saved.")}</Alert> : null}

      <div className="flex justify-end gap-2 pt-1">
        <Button type="button" variant="secondary" onClick={onCancel} disabled={saving}>Cancel</Button>
        <Button type="submit" disabled={saving || editorHtml === null}>
          {saving ? "Saving..." : question ? "Save changes" : "Add question"}
        </Button>
      </div>
    </form>
  );
}

/** Images in the editor that finished uploading (or were there already). */
function countImages(html: string, known: Map<string, string>): number {
  let n = 0;
  for (const m of html.matchAll(/<img\b[^>]*\bsrc="([^"]*)"/g)) {
    if (known.has(m[1]) || m[1].startsWith("/literacy-images/")) n++;
  }
  return n;
}

/** New question / Edit question, 880 px. Closing with unsaved changes asks
 *  first. questionId null with open is a new question. */
export function QuestionDialog({ open, questionId, onOpenChange }: {
  open: boolean;
  questionId: string | null;
  onOpenChange: (open: boolean) => void;
}) {
  const [dirty, setDirty] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const [overlay, setOverlay] = useState<HTMLDivElement | null>(null);
  const { data: question, isLoading, isError } = useBankQuestion(open ? questionId : null);

  const close = () => {
    setConfirming(false);
    setDirty(false);
    onOpenChange(false);
  };
  const requestClose = () => (dirty ? setConfirming(true) : close());
  const editing = questionId !== null;

  return (
    <>
      <Dialog open={open} onOpenChange={(next) => (next ? onOpenChange(true) : requestClose())}>
        <DialogContent
          className="max-h-[calc(100vh-2rem)] max-w-[880px] overflow-y-auto p-5"
          // While a CKEditor balloon is open, Escape closes the balloon.
          onEscapeKeyDown={(e) => {
            if (overlay?.querySelector(".ck-balloon-panel_visible:not(.ck-powered-by-balloon)")) e.preventDefault();
          }}
        >
          <DialogHeader className="mb-2">
            <DialogTitle>{editing ? "Edit question" : "New question"}</DialogTitle>
            <DialogDescription>Every student answers every question in the bank.</DialogDescription>
          </DialogHeader>
          <div ref={setOverlay} className="task-editor-overlay fixed top-0 left-0 z-[60]" />
          {isError ? (
            <Alert variant="error">The question could not be loaded. Please try again.</Alert>
          ) : editing && (isLoading || !question) ? (
            <EditorPlaceholder text="Loading question..." />
          ) : (
            open && overlay && (
              <QuestionForm
                key={question?.id ?? "new"}
                question={editing ? (question ?? null) : null}
                overlay={overlay}
                onDirtyChange={setDirty}
                onCancel={requestClose}
                onSaved={close}
              />
            )
          )}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Discard changes?"
        description="Your changes to this question will be lost."
        confirmLabel="Discard"
        cancelLabel="Keep editing"
        destructive
        onConfirm={close}
      />
    </>
  );
}
