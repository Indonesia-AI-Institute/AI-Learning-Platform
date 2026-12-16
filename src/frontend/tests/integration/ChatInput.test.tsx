import { describe, it, expect, mock, beforeEach } from "bun:test";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ChatInput } from "@/components/chat/ChatInput";

describe("ChatInput", () => {
  let onSend: ReturnType<typeof mock>;
  let onStop: ReturnType<typeof mock>;

  beforeEach(() => {
    onSend = mock();
    onStop = mock();
  });

  function textarea() {
    return screen.getByRole("textbox", { name: "Your message" });
  }

  it("sends the trimmed message and clears the input on button click", async () => {
    const user = userEvent.setup();
    render(<ChatInput onSend={onSend} isStreaming={false} />);

    await user.type(textarea(), "  Hello there  ");
    await user.click(screen.getByRole("button"));

    expect(onSend).toHaveBeenCalledWith("Hello there");
    expect(textarea()).toHaveValue("");
  });

  it("sends on Enter", async () => {
    const user = userEvent.setup();
    render(<ChatInput onSend={onSend} isStreaming={false} />);

    await user.type(textarea(), "Quick message{Enter}");

    expect(onSend).toHaveBeenCalledWith("Quick message");
  });

  it("inserts a newline on Shift+Enter instead of sending", async () => {
    const user = userEvent.setup();
    render(<ChatInput onSend={onSend} isStreaming={false} />);

    await user.type(textarea(), "line one{Shift>}{Enter}{/Shift}line two");

    expect(onSend).not.toHaveBeenCalled();
    expect(textarea()).toHaveValue("line one\nline two");
  });

  it("does not send an empty or whitespace-only message", async () => {
    const user = userEvent.setup();
    render(<ChatInput onSend={onSend} isStreaming={false} />);

    await user.type(textarea(), "   {Enter}");

    expect(onSend).not.toHaveBeenCalled();
  });

  it("disables the send button while there is no text", () => {
    render(<ChatInput onSend={onSend} isStreaming={false} />);
    expect(screen.getByRole("button")).toBeDisabled();
  });

  it("disables the textarea when disabled prop is set", () => {
    render(<ChatInput onSend={onSend} isStreaming={false} disabled />);
    expect(textarea()).toBeDisabled();
  });

  it("shows a stop button instead of send while streaming, and disables the textarea", () => {
    render(<ChatInput onSend={onSend} onStop={onStop} isStreaming />);

    expect(textarea()).toBeDisabled();
    const button = screen.getByRole("button");
    expect(button).not.toBeDisabled();
  });

  it("calls onStop when the stop button is clicked while streaming", async () => {
    const user = userEvent.setup();
    render(<ChatInput onSend={onSend} onStop={onStop} isStreaming />);

    await user.click(screen.getByRole("button"));

    expect(onStop).toHaveBeenCalledTimes(1);
    expect(onSend).not.toHaveBeenCalled();
  });

  it("ignores Enter while already streaming", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<ChatInput onSend={onSend} isStreaming={false} />);

    await user.type(textarea(), "typed before streaming started");
    rerender(<ChatInput onSend={onSend} isStreaming />);

    await user.type(textarea(), "{Enter}");

    expect(onSend).not.toHaveBeenCalled();
  });

  it("shows the counter from 3,600 characters and blocks a send over 4,000 (PRD p.24)", async () => {
    const { fireEvent } = await import("@testing-library/react");
    render(<ChatInput onSend={onSend} isStreaming={false} />);

    fireEvent.change(textarea(), { target: { value: "a".repeat(3599) } });
    expect(screen.queryByText(/\/ 4,000/)).toBeNull();

    fireEvent.change(textarea(), { target: { value: "a".repeat(3600) } });
    expect(screen.getByText("3,600 / 4,000")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send message" })).not.toBeDisabled();

    fireEvent.change(textarea(), { target: { value: "a".repeat(4001) } });
    expect(screen.getByText(/4,001 \/ 4,000/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Send message" })).toBeDisabled();
  });

  it("offline, waits and sends once back online (PRD p.34)", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<ChatInput onSend={onSend} isStreaming={false} online={false} />);

    await user.type(textarea(), "Queued{Enter}");
    expect(onSend).not.toHaveBeenCalled();
    expect(screen.getByRole("status")).toHaveTextContent("You are offline");

    act(() => { window.dispatchEvent(new Event("online")); });
    rerender(<ChatInput onSend={onSend} isStreaming={false} online />);
    expect(onSend).toHaveBeenCalledTimes(1);
    expect(onSend).toHaveBeenCalledWith("Queued");
    expect(textarea()).toHaveValue("");
  });

  it("keeps the text when the send is refused", async () => {
    const user = userEvent.setup();
    const refuse = mock(() => false);
    render(<ChatInput onSend={refuse} isStreaming={false} />);

    await user.type(textarea(), "Stay{Enter}");
    expect(refuse).toHaveBeenCalled();
    expect(textarea()).toHaveValue("Stay");
  });

  it("puts back text a failed send returned", () => {
    render(<ChatInput onSend={onSend} isStreaming={false} restore={{ text: "Back again", at: 1 }} />);
    expect(textarea()).toHaveValue("Back again");
  });

  it("offers Attach only when the model accepts images (D-031 Q-1)", () => {
    const upload = mock(async () => ({ id: "i1", url: "/chat-images/i1" }));
    const { rerender } = render(<ChatInput onSend={onSend} isStreaming={false} onUpload={upload} />);
    expect(screen.queryByRole("button", { name: "Attach an image" })).toBeNull();
    rerender(<ChatInput onSend={onSend} isStreaming={false} acceptsImages onUpload={upload} />);
    expect(screen.getByRole("button", { name: "Attach an image" })).toBeInTheDocument();
  });

  const pickCases = [
    { name: "a GIF is refused", file: () => new File(["g"], "a.gif", { type: "image/gif" }), error: "Images must be PNG or JPG.", uploads: 0 },
    { name: "a PNG is uploaded and sent with the message", file: () => new File(["p"], "a.png", { type: "image/png" }), error: null, uploads: 1 },
  ];
  for (const c of pickCases) {
    it(c.name, async () => {
      const user = userEvent.setup({ applyAccept: false });
      const upload = mock(async () => ({ id: "i1", url: "/chat-images/i1" }));
      const prev = URL.createObjectURL;
      URL.createObjectURL = () => "blob:preview";
      try {
        render(<ChatInput onSend={onSend} isStreaming={false} acceptsImages onUpload={upload} />);
        await user.upload(screen.getByLabelText("Attach images"), c.file());
        expect(upload).toHaveBeenCalledTimes(c.uploads);
        if (c.error) {
          expect(screen.getByRole("alert")).toHaveTextContent(c.error);
          return;
        }
        expect(await screen.findByRole("img", { name: "Image 1 to send" })).toBeInTheDocument();
        await user.type(textarea(), "See this{Enter}");
        expect(onSend).toHaveBeenCalledWith("See this", { imageIds: ["i1"], imagePreviews: ["blob:preview"] });
        expect(screen.queryByRole("img", { name: "Image 1 to send" })).toBeNull();
      } finally {
        URL.createObjectURL = prev;
      }
    });
  }
});
