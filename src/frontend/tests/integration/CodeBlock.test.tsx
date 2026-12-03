import { describe, it, expect, mock, afterEach } from "bun:test";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CodeBlock } from "@/components/ui/code-block";
import { MarkdownContent } from "@/components/chat/MarkdownContent";

const originalClipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");

function stubClipboard(writeText: (text: string) => Promise<void>) {
  Object.defineProperty(navigator, "clipboard", {
    value: { writeText },
    configurable: true,
  });
}

afterEach(() => {
  if (originalClipboard) {
    Object.defineProperty(navigator, "clipboard", originalClipboard);
  }
});

describe("CodeBlock", () => {
  it("shows the language and the code", () => {
    render(<CodeBlock code={'print("hi")'} language="python" />);
    expect(screen.getByText("python")).toBeInTheDocument();
    expect(screen.getByText(/print/)).toBeInTheDocument();
  });

  it("copies the code and confirms it", async () => {
    // userEvent.setup() installs its own clipboard stub, so set it up first
    // and replace that stub with one we can inspect.
    const user = userEvent.setup();
    const writeText = mock(() => Promise.resolve());
    stubClipboard(writeText);
    render(<CodeBlock code="x = 1" language="python" />);

    await user.click(screen.getByRole("button", { name: "Copy" }));

    expect(writeText).toHaveBeenCalledWith("x = 1");
    expect(await screen.findByRole("button", { name: "Copied" })).toBeInTheDocument();
  });

  it("says so when the clipboard is unavailable", async () => {
    const user = userEvent.setup();
    stubClipboard(() => Promise.reject(new Error("not allowed")));
    render(<CodeBlock code="x = 1" />);

    await user.click(screen.getByRole("button", { name: "Copy" }));

    expect(await screen.findByRole("button", { name: "Copy failed" })).toBeInTheDocument();
  });
});

describe("MarkdownContent code", () => {
  it("renders inline code as inline code", () => {
    const { container } = render(<MarkdownContent content="Use `a = g·sinθ` here." />);
    expect(container.querySelector("code")).toHaveTextContent("a = g·sinθ");
    expect(screen.queryByRole("button", { name: "Copy" })).toBeNull();
  });

  it("renders a fenced block with a language as a code block", () => {
    render(<MarkdownContent content={"```python\nprint(1)\n```"} />);
    expect(screen.getByText("python")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy" })).toBeInTheDocument();
  });

  it("renders a fenced block without a language as a code block too", () => {
    render(<MarkdownContent content={"```\nline one\nline two\n```"} />);
    expect(screen.getByText("text")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Copy" })).toBeInTheDocument();
  });
});
