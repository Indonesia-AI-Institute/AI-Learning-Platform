import { describe, it, expect } from "bun:test";
import { act, renderHook, waitFor } from "@testing-library/react";
import { http, HttpResponse, delay } from "msw";
import { server } from "../mocks/server";
import { useChat } from "@/hooks/useChat";
import { withQueryClient } from "./testUtils";

const STREAM_URL = "http://localhost:8000/api/v1/chat/sessions/:sessionId/stream";
const RETRY_URL = "http://localhost:8000/api/v1/chat/sessions/:sessionId/retry";
const FAILED = "The tutor could not reply. Try again.";

/** The API's stream: one JSON event per data line, then done or error. */
function sseStream(chunks: string[], end: "done" | "error" = "done") {
  return new ReadableStream({
    async start(controller) {
      const encoder = new TextEncoder();
      for (const chunk of chunks) {
        controller.enqueue(encoder.encode(`data: ${JSON.stringify({ t: chunk })}\n\n`));
      }
      const last = end === "done" ? { done: true } : { error: FAILED };
      controller.enqueue(encoder.encode(`data: ${JSON.stringify(last)}\n\n`));
      controller.close();
    },
  });
}

const sse = (body: ReadableStream) => new HttpResponse(body, { headers: { "Content-Type": "text/event-stream" } });

describe("useChat — sendMessage streaming", () => {
  it("keeps the reply's web sources, sent before done (D-035)", async () => {
    const sources = [{ kind: "fetch", title: "Newton's laws", url: "https://en.wikipedia.org/wiki/Newton" }];
    server.use(http.post(STREAM_URL, () => sse(new ReadableStream({
      start(c) {
        const e = new TextEncoder();
        c.enqueue(e.encode(`data: ${JSON.stringify({ t: "Force is mass times acceleration." })}\n\n`));
        c.enqueue(e.encode(`data: ${JSON.stringify({ sources })}\n\n`));
        c.enqueue(e.encode(`data: ${JSON.stringify({ done: true })}\n\n`));
        c.close();
      },
    }))));
    const { result } = renderHook(() => useChat({ sessionId: "session-1" }), { wrapper: withQueryClient() });
    act(() => {
      result.current.sendMessage("What is F=ma?");
    });
    await waitFor(() => expect(result.current.isStreaming).toBe(false));
    expect(result.current.messages[1]).toMatchObject({ role: "assistant", content: "Force is mass times acceleration.", sources });
  });

  it("appends the user message immediately, then streams and finalizes the assistant reply", async () => {
    // Spaces and newlines inside tokens arrive intact (JSON events).
    server.use(http.post(STREAM_URL, () => sse(sseStream(["Hello,", " ", "world", "!\n\n", "- item"]))));

    const { result } = renderHook(
      () => useChat({ sessionId: "session-1" }),
      { wrapper: withQueryClient() }
    );

    act(() => {
      result.current.sendMessage("Hi there");
    });

    // User message appears synchronously with the send call.
    expect(result.current.messages).toHaveLength(1);
    expect(result.current.messages[0]).toMatchObject({ role: "user", content: "Hi there" });
    expect(result.current.isStreaming).toBe(true);

    await waitFor(() => expect(result.current.isStreaming).toBe(false));

    expect(result.current.messages).toHaveLength(2);
    expect(result.current.messages[1]).toMatchObject({
      role: "assistant",
      content: "Hello, world!\n\n- item",
    });
    expect(result.current.streamingContent).toBe("");
    expect(result.current.error).toBeNull();
  });

  it("ignores empty or whitespace-only input", async () => {
    const { result } = renderHook(
      () => useChat({ sessionId: "session-1" }),
      { wrapper: withQueryClient() }
    );

    act(() => {
      result.current.sendMessage("   ");
    });

    expect(result.current.messages).toHaveLength(0);
    expect(result.current.isStreaming).toBe(false);
  });

  it("ignores a second send while already streaming", async () => {
    server.use(
      http.post(STREAM_URL, async () => {
        await delay(50);
        return new HttpResponse(sseStream(["done"]), {
          headers: { "Content-Type": "text/event-stream" },
        });
      })
    );

    const { result } = renderHook(
      () => useChat({ sessionId: "session-1" }),
      { wrapper: withQueryClient() }
    );

    act(() => {
      result.current.sendMessage("first");
    });
    act(() => {
      result.current.sendMessage("second");
    });

    // Only the first user message should have been appended — the guard
    // at the top of sendMessage bails out while isStreaming is already true.
    expect(result.current.messages).toHaveLength(1);
    expect(result.current.messages[0].content).toBe("first");

    await waitFor(() => expect(result.current.isStreaming).toBe(false));
  });

  it("sends the attached image ids with the message", async () => {
    let sent: unknown = null;
    server.use(
      http.post(STREAM_URL, async ({ request }) => {
        sent = await request.json();
        return sse(sseStream(["ok"]));
      })
    );
    const { result } = renderHook(() => useChat({ sessionId: "session-1" }), { wrapper: withQueryClient() });

    act(() => {
      result.current.sendMessage("Look", { imageIds: ["img-1"], imagePreviews: ["blob:x"] });
    });

    expect(result.current.messages[0].images).toEqual(["blob:x"]);
    await waitFor(() => expect(result.current.isStreaming).toBe(false));
    expect(sent).toEqual({ messages: [{ role: "user", content: "Look" }], image_ids: ["img-1"] });
  });

  it("stopStream aborts the in-flight request without setting an error", async () => {
    server.use(
      http.post(STREAM_URL, async () => {
        await delay(200);
        return new HttpResponse(sseStream(["late"]), {
          headers: { "Content-Type": "text/event-stream" },
        });
      })
    );

    const { result } = renderHook(
      () => useChat({ sessionId: "session-1" }),
      { wrapper: withQueryClient() }
    );

    act(() => {
      result.current.sendMessage("Hi");
    });
    expect(result.current.isStreaming).toBe(true);

    act(() => {
      result.current.stopStream();
    });

    expect(result.current.isStreaming).toBe(false);
    expect(result.current.streamingContent).toBe("");
    expect(result.current.error).toBeNull();
  });
});

describe("useChat — a failed reply keeps the message and offers Retry (PRD p.25, D-031 Q-3)", () => {
  const cases = [
    { name: "502 before the first word", reply: () => HttpResponse.json({ detail: FAILED }, { status: 502 }) },
    { name: "504 timeout", reply: () => HttpResponse.json({ detail: FAILED }, { status: 504 }) },
    { name: "error event mid-stream", reply: () => sse(sseStream(["Half"], "error")) },
    { name: "stream cut without done", reply: () => sse(new ReadableStream({ start(c) { c.enqueue(new TextEncoder().encode('data: {"t":"cut"}\n\n')); c.close(); } })) },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      server.use(
        http.post(STREAM_URL, c.reply),
        http.post(RETRY_URL, () => sse(sseStream(["Second try"]))),
      );
      const { result } = renderHook(() => useChat({ sessionId: "session-1" }), { wrapper: withQueryClient() });

      act(() => {
        result.current.sendMessage("Hi");
      });
      await waitFor(() => expect(result.current.isStreaming).toBe(false));
      expect(result.current.error).toBe(FAILED);
      expect(result.current.canRetry).toBe(true);
      expect(result.current.messages.map((m) => m.content)).toEqual(["Hi"]);

      act(() => {
        result.current.retry();
      });
      await waitFor(() => expect(result.current.messages).toHaveLength(2));
      expect(result.current.messages[1]).toMatchObject({ role: "assistant", content: "Second try" });
      expect(result.current.error).toBeNull();
      expect(result.current.canRetry).toBe(false);
    });
  }

  it("a refused message (400) goes back to the composer", async () => {
    server.use(http.post(STREAM_URL, () => HttpResponse.json({ detail: "Images must be PNG or JPG." }, { status: 400 })));
    const { result } = renderHook(() => useChat({ sessionId: "session-1" }), { wrapper: withQueryClient() });

    act(() => {
      result.current.sendMessage("Draft");
    });
    await waitFor(() => expect(result.current.isStreaming).toBe(false));
    expect(result.current.error).toBe("Images must be PNG or JPG.");
    expect(result.current.messages).toHaveLength(0);
    expect(result.current.restore?.text).toBe("Draft");
    expect(result.current.canRetry).toBe(false);
  });

  it("Stop keeps the partial reply", async () => {
    let release: () => void = () => {};
    const held = new Promise<void>((r) => { release = r; });
    server.use(
      http.post(STREAM_URL, () =>
        sse(new ReadableStream({
          async start(ctrl) {
            ctrl.enqueue(new TextEncoder().encode('data: {"t":"Partial answer"}\n\n'));
            await held;
            ctrl.close();
          },
        }))
      )
    );
    const { result } = renderHook(() => useChat({ sessionId: "session-1" }), { wrapper: withQueryClient() });

    act(() => {
      result.current.sendMessage("Hi");
    });
    await waitFor(() => expect(result.current.streamingContent).toBe("Partial answer"));
    act(() => {
      result.current.stopStream();
    });
    release();

    expect(result.current.isStreaming).toBe(false);
    expect(result.current.messages.map((m) => m.content)).toEqual(["Hi", "Partial answer"]);
  });
});

describe("useChat — resetMessages", () => {
  it("replaces the message list wholesale (used to sync in fetched history)", () => {
    const { result } = renderHook(
      () => useChat({ sessionId: "session-1" }),
      { wrapper: withQueryClient() }
    );

    act(() => {
      result.current.resetMessages([
        { role: "user", content: "old", created_at: new Date().toISOString() },
      ]);
    });

    expect(result.current.messages).toHaveLength(1);
    expect(result.current.messages[0].content).toBe("old");
  });
});

describe("useChat — a refused send (PRD flow 5)", () => {
  const cases = [
    { name: "task ended a minute ago", note: "This task ended on Thu 17 Dec. Your chat stays readable but takes no new messages." },
    { name: "completed elsewhere", note: "You completed this task. Your chat stays readable but takes no new messages." },
    { name: "removed from the class mid-chat", note: "You are not enrolled in this class." },
  ];
  for (const c of cases) {
    it(`${c.name}: drops the message, keeps its text, shows the note and locks`, async () => {
      server.use(http.post(STREAM_URL, () => HttpResponse.json({ detail: c.note }, { status: 403 })));
      let locked: string | null = null;
      const { result } = renderHook(
        () => useChat({ sessionId: "session-1", onLocked: (note) => { locked = note; } }),
        { wrapper: withQueryClient() }
      );

      act(() => {
        result.current.sendMessage("Hi");
      });

      await waitFor(() => expect(locked).toBe(c.note));
      expect(result.current.error).toBe(c.note);
      expect(result.current.isStreaming).toBe(false);
      expect(result.current.messages).toHaveLength(0);
      // The text is kept for the student (PRD p.36, WP-13).
      expect(result.current.restore?.text).toBe("Hi");
    });
  }
});
