"use client";

import { useId, useState } from "react";

import { SELECT, TEXTAREA } from "@/components/admin/CatalogParts";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { useWebTests } from "@/hooks/useAISettings";
import {
  fetchSave,
  MSG,
  READER_SERVICES,
  SAVED_KEY,
  SEARCH_PROVIDERS,
  searchSave,
  type DraftErrors,
  type SettingsDraft,
  type WebFetchDraft,
  type WebSearchDraft,
} from "@/lib/aiSettings";
import { getErrorMessage } from "@/lib/errors";
import { cn } from "@/lib/utils";
import type { ReaderService, SearchProvider } from "@/types/aiSettings.types";

function Card({ id, title, note, children }: { id: string; title: string; note: string; children: React.ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex flex-col gap-3.5 rounded-lg border border-border bg-card p-4">
      <div className="flex flex-col gap-0.5">
        <h2 id={id} className="font-display text-[15px] font-semibold">{title}</h2>
        <span className="max-w-[640px] text-xs leading-normal text-muted-foreground">{note}</span>
      </div>
      {children}
    </section>
  );
}

function Hint({ id, error, hint }: { id: string; error?: string; hint?: string }) {
  if (error) return <p id={`${id}-hint`} className="text-xs text-destructive">{error}</p>;
  if (hint) return <p id={`${id}-hint`} className="text-xs text-muted-foreground">{hint}</p>;
  // Inputs always point aria-describedby here, so the id must exist.
  return <span id={`${id}-hint`} hidden />;
}

function SwitchRow({ id, label, note, checked, onChange, disabled }: {
  id: string;
  label: string;
  note: string;
  checked: boolean;
  onChange?: (on: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <div className="flex items-start justify-between gap-3">
      <div className="flex flex-col gap-0.5">
        <label htmlFor={id} className="text-sm font-semibold">{label}</label>
        <span className="text-xs text-muted-foreground">{note}</span>
      </div>
      <Switch id={id} checked={checked} onCheckedChange={onChange} disabled={disabled} />
    </div>
  );
}

function TestLine({ result }: { result: { ok: boolean; message: string } | null }) {
  if (!result) return null;
  return (
    <p aria-live="polite" className={cn("text-xs font-medium", result.ok ? "text-success" : "text-destructive")}>
      {result.message}
    </p>
  );
}

/** The key field: blank keeps the stored key, which belongs to one service. */
function KeyField({ id, label, value, stored, error, onChange }: {
  id: string;
  label: string;
  value: string;
  stored: string | null;
  error?: string;
  onChange: (v: string) => void;
}) {
  return (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        type="password"
        autoComplete="off"
        className="font-mono"
        placeholder={stored ? SAVED_KEY : ""}
        aria-invalid={!!error}
        aria-describedby={`${id}-hint`}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <Hint id={id} error={error} hint={stored ? `Saved key ${stored}` : undefined} />
    </div>
  );
}

function SearchCard({ draft, errors, onChange }: {
  draft: WebSearchDraft;
  errors: DraftErrors;
  onChange: (patch: Partial<WebSearchDraft>) => void;
}) {
  const ids = { on: useId(), prov: useId(), key: useId(), engine: useId(), url: useId(), n: useId(), safe: useId(), block: useId() };
  const tests = useWebTests();
  const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);
  const stored = draft.keyFor === draft.provider ? draft.keyMask : null;

  const test = () => {
    if (!draft.enabled) return setResult({ ok: false, message: MSG.webSearchOff });
    if (draft.provider === "searxng" && !draft.url.trim()) return setResult({ ok: false, message: MSG.webURLFirst });
    setResult(null);
    tests.search.mutate(searchSave(draft), {
      onSuccess: (r) => setResult({ ok: r.ok, message: r.message }),
      onError: (e) => setResult({ ok: false, message: getErrorMessage(e, "The test could not run. Please try again.") }),
    });
  };

  return (
    <Card id="web-search-h" title="Web search" note="Lets tutors find current information. Search is separate from fetching a page.">
      <SwitchRow
        id={ids.on}
        label="Allow web search"
        note="Tutor agents can look things up on the web when an agent has the tool turned on."
        checked={draft.enabled}
        onChange={(enabled) => onChange({ enabled })}
      />
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={ids.prov}>Search provider</Label>
          <select
            id={ids.prov}
            className={SELECT}
            value={draft.provider}
            onChange={(e) => onChange({ provider: e.target.value as SearchProvider })}
          >
            {SEARCH_PROVIDERS.map((p) => (
              <option key={p.value} value={p.value}>{p.label}</option>
            ))}
          </select>
        </div>
        {draft.provider === "searxng" ? (
          <div className="space-y-1.5">
            <Label htmlFor={ids.url}>Instance URL</Label>
            <Input
              id={ids.url}
              className="font-mono"
              placeholder="https://searx.internal"
              aria-invalid={!!errors["web.search.url"]}
              aria-describedby={`${ids.url}-hint`}
              value={draft.url}
              onChange={(e) => onChange({ url: e.target.value })}
            />
            <Hint id={ids.url} error={errors["web.search.url"]} hint="Your self-hosted SearXNG address." />
          </div>
        ) : (
          <KeyField
            id={ids.key}
            label="API key"
            value={draft.apiKey}
            stored={stored}
            error={errors["web.search.key"]}
            onChange={(apiKey) => onChange({ apiKey })}
          />
        )}
      </div>
      {draft.provider === "google" && (
        <div className="space-y-1.5 sm:max-w-[calc(50%-0.375rem)]">
          <Label htmlFor={ids.engine}>Search engine ID</Label>
          <Input
            id={ids.engine}
            className="font-mono"
            aria-invalid={!!errors["web.search.engineId"]}
            aria-describedby={`${ids.engine}-hint`}
            value={draft.engineId}
            onChange={(e) => onChange({ engineId: e.target.value })}
          />
          <Hint id={ids.engine} error={errors["web.search.engineId"]} hint="The cx value of your Programmable Search Engine." />
        </div>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={ids.n}>Results per search</Label>
          <Input
            id={ids.n}
            type="number"
            inputMode="numeric"
            min={1}
            max={10}
            step={1}
            aria-invalid={!!errors["web.search.results"]}
            aria-describedby={`${ids.n}-hint`}
            value={draft.results}
            onChange={(e) => onChange({ results: e.target.value })}
          />
          <Hint id={ids.n} error={errors["web.search.results"]} hint="Between 1 and 10." />
        </div>
      </div>
      <SwitchRow
        id={ids.safe}
        label="Safe search"
        note="Filter explicit results. Keep this on for students."
        checked={draft.safe}
        onChange={(safe) => onChange({ safe })}
      />
      <div className="space-y-1.5">
        <Label htmlFor={ids.block}>Blocked domains</Label>
        <textarea
          id={ids.block}
          rows={3}
          className={`${TEXTAREA} font-mono text-xs`}
          placeholder="One domain per line"
          aria-invalid={!!errors["web.search.blocked"]}
          aria-describedby={`${ids.block}-hint`}
          value={draft.blocked}
          onChange={(e) => onChange({ blocked: e.target.value })}
        />
        <Hint id={ids.block} error={errors["web.search.blocked"]} hint="Results from these sites are never shown to tutors." />
      </div>
      <div className="flex flex-wrap items-center gap-3">
        <Button type="button" variant="secondary" size="sm" disabled={tests.search.isPending} onClick={test}>
          {tests.search.isPending ? "Testing..." : "Test search"}
        </Button>
        <TestLine result={result} />
      </div>
    </Card>
  );
}

function FetchCard({ draft, errors, onChange }: {
  draft: WebFetchDraft;
  errors: DraftErrors;
  onChange: (patch: Partial<WebFetchDraft>) => void;
}) {
  const ids = {
    on: useId(), mode: useId(), reader: useId(), key: useId(), timeout: useId(), size: useId(), robots: useId(),
    priv: useId(), allow: useId(), url: useId(),
  };
  const tests = useWebTests();
  const [url, setUrl] = useState("https://en.wikipedia.org/wiki/Newton%27s_laws_of_motion");
  const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);
  const stored = draft.keyFor === draft.reader ? draft.keyMask : null;

  const test = () => {
    if (!draft.enabled) return setResult({ ok: false, message: MSG.webFetchOff });
    if (!/^https?:\/\/[^/\s]+/i.test(url.trim())) return setResult({ ok: false, message: MSG.webTestURL });
    setResult(null);
    tests.fetch.mutate({ body: fetchSave(draft), url: url.trim() }, {
      onSuccess: (r) => setResult({ ok: r.ok, message: r.message }),
      onError: (e) => setResult({ ok: false, message: getErrorMessage(e, "The test could not run. Please try again.") }),
    });
  };

  return (
    <Card id="web-fetch-h" title="Web fetch" note="Lets tutors read a specific page. Some limits below are fixed for safety.">
      <SwitchRow
        id={ids.on}
        label="Allow web fetch"
        note="Tutor agents can open a link and read the page, for example one a student pastes."
        checked={draft.enabled}
        onChange={(enabled) => onChange({ enabled })}
      />
      <fieldset className="space-y-1.5">
        <legend className="text-sm font-medium">How pages are fetched</legend>
        <div role="radiogroup" aria-describedby={`${ids.mode}-hint`} className="flex flex-wrap gap-2">
          {([["direct", "Direct request"], ["reader", "Reader service"]] as const).map(([value, label]) => (
            <label
              key={value}
              className={cn(
                "flex cursor-pointer items-center gap-2 rounded-md border px-3 py-1.5 text-sm",
                draft.mode === value ? "border-primary bg-accent text-accent-foreground" : "border-input",
              )}
            >
              <input
                type="radio"
                name={ids.mode}
                value={value}
                className="accent-primary"
                checked={draft.mode === value}
                onChange={() => onChange({ mode: value })}
              />
              {label}
            </label>
          ))}
        </div>
        <Hint id={ids.mode} hint="A reader service handles scripts and returns clean text." />
      </fieldset>
      {draft.mode === "reader" && (
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <Label htmlFor={ids.reader}>Reader service</Label>
            <select
              id={ids.reader}
              className={SELECT}
              value={draft.reader}
              onChange={(e) => onChange({ reader: e.target.value as ReaderService })}
            >
              {READER_SERVICES.map((r) => (
                <option key={r.value} value={r.value}>{r.label}</option>
              ))}
            </select>
          </div>
          <KeyField
            id={ids.key}
            label="Service API key"
            value={draft.apiKey}
            stored={stored}
            error={errors["web.fetch.key"]}
            onChange={(apiKey) => onChange({ apiKey })}
          />
        </div>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={ids.timeout}>Timeout</Label>
          <Input
            id={ids.timeout}
            type="number"
            inputMode="numeric"
            min={1}
            max={30}
            step={1}
            aria-invalid={!!errors["web.fetch.timeout"]}
            aria-describedby={`${ids.timeout}-hint`}
            value={draft.timeout}
            onChange={(e) => onChange({ timeout: e.target.value })}
          />
          <Hint id={ids.timeout} error={errors["web.fetch.timeout"]} hint="Seconds to wait for a page." />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={ids.size}>Max page size</Label>
          <Input
            id={ids.size}
            type="number"
            inputMode="numeric"
            min={1}
            max={5}
            step={1}
            aria-invalid={!!errors["web.fetch.maxMb"]}
            aria-describedby={`${ids.size}-hint`}
            value={draft.maxMb}
            onChange={(e) => onChange({ maxMb: e.target.value })}
          />
          <Hint id={ids.size} error={errors["web.fetch.maxMb"]} hint="Megabytes. Larger pages are cut off." />
        </div>
      </div>
      <SwitchRow
        id={ids.robots}
        label="Respect robots.txt"
        note="Skip pages that ask not to be read by automated tools."
        checked={draft.robots}
        onChange={(robots) => onChange({ robots })}
      />
      <SwitchRow
        id={ids.priv}
        label="Block private network addresses"
        note="Always on. Stops fetches to internal servers and cloud metadata addresses."
        checked
        disabled
      />
      <div className="space-y-1.5">
        <Label htmlFor={ids.allow}>Allowed domains</Label>
        <textarea
          id={ids.allow}
          rows={3}
          className={`${TEXTAREA} font-mono text-xs`}
          placeholder="One domain per line. Leave empty to allow any public site."
          aria-invalid={!!errors["web.fetch.allowed"]}
          aria-describedby={`${ids.allow}-hint`}
          value={draft.allowed}
          onChange={(e) => onChange({ allowed: e.target.value })}
        />
        <Hint id={ids.allow} error={errors["web.fetch.allowed"]} hint="When filled in, only these sites can be fetched." />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor={ids.url}>Test URL</Label>
        <div className="flex flex-wrap items-center gap-2">
          <Input
            id={ids.url}
            className="max-w-[460px] flex-1 font-mono"
            placeholder="https://example.org"
            value={url}
            onChange={(e) => setUrl(e.target.value)}
          />
          <Button type="button" variant="secondary" size="sm" disabled={tests.fetch.isPending} onClick={test}>
            {tests.fetch.isPending ? "Testing..." : "Test fetch"}
          </Button>
        </div>
        <TestLine result={result} />
      </div>
    </Card>
  );
}

/** PRD P-6 and P-7 in the Admin-Settings design (D-035): saved by the page's Save changes. */
export function WebToolsTab({ draft, errors, onChange }: {
  draft: SettingsDraft;
  errors: DraftErrors;
  onChange: (next: SettingsDraft) => void;
}) {
  return (
    <div className="flex flex-col gap-3">
      <SearchCard
        draft={draft.web.search}
        errors={errors}
        onChange={(patch) => onChange({ ...draft, web: { ...draft.web, search: { ...draft.web.search, ...patch } } })}
      />
      <FetchCard
        draft={draft.web.fetch}
        errors={errors}
        onChange={(patch) => onChange({ ...draft, web: { ...draft.web, fetch: { ...draft.web.fetch, ...patch } } })}
      />
    </div>
  );
}
