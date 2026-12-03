import { describe, it, expect } from "bun:test";
import { render, screen } from "@testing-library/react";
import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";

describe("Alert", () => {
  it("interrupts screen readers for errors", () => {
    render(<Alert variant="error">Could not save. Try again.</Alert>);
    expect(screen.getByRole("alert")).toHaveTextContent("Could not save. Try again.");
  });

  it("announces other messages politely", () => {
    render(<Alert variant="success">Saved. Your changes are live.</Alert>);
    expect(screen.getByRole("status")).toHaveTextContent("Saved. Your changes are live.");
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("Badge", () => {
  it("carries its state in words; the dot is decoration only", () => {
    const { container } = render(
      <Badge variant="success" dot>
        Active
      </Badge>
    );
    expect(screen.getByText("Active")).toBeInTheDocument();
    expect(container.querySelector('[aria-hidden="true"]')).not.toBeNull();
  });
});
