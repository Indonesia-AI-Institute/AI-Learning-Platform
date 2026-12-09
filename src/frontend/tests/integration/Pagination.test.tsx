import { describe, it, expect, mock } from "bun:test";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Pagination } from "@/components/ui/pagination";

describe("Pagination", () => {
  it("shows the range of items on the current page", () => {
    render(<Pagination page={1} pageSize={5} total={8} onPageChange={mock()} />);
    expect(screen.getByText("Showing 1 to 5 of 8")).toBeInTheDocument();
  });

  it("names what it counts when given a noun", () => {
    const { rerender } = render(<Pagination page={2} pageSize={12} total={16} noun="classes" onPageChange={mock()} />);
    expect(screen.getByText("Showing 13–16 of 16 classes")).toBeInTheDocument();
    rerender(<Pagination page={1} pageSize={12} total={0} noun="classes" onPageChange={mock()} />);
    expect(screen.getByText("0 classes")).toBeInTheDocument();
  });

  it("says there are no results when the total is zero", () => {
    render(<Pagination page={1} pageSize={5} total={0} onPageChange={mock()} />);
    expect(screen.getByText("No results")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();
  });

  it("marks the current page and disables Previous on the first page", () => {
    render(<Pagination page={1} pageSize={5} total={8} onPageChange={mock()} />);
    expect(screen.getByRole("button", { name: "Page 1" })).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("button", { name: "Page 2" })).not.toHaveAttribute("aria-current");
    expect(screen.getByRole("button", { name: "Previous page" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Next page" })).toBeEnabled();
  });

  it("disables Next on the last page", () => {
    render(<Pagination page={2} pageSize={5} total={8} onPageChange={mock()} />);
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();
  });

  it("reports the page the user picks", async () => {
    const user = userEvent.setup();
    const onPageChange = mock();
    render(<Pagination page={1} pageSize={5} total={8} onPageChange={onPageChange} />);

    await user.click(screen.getByRole("button", { name: "Page 2" }));
    expect(onPageChange).toHaveBeenLastCalledWith(2);

    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(onPageChange).toHaveBeenLastCalledWith(2);
  });

  it("only shows the items-per-page select when it can be changed", async () => {
    const user = userEvent.setup();
    const { rerender } = render(
      <Pagination page={1} pageSize={5} total={8} onPageChange={mock()} />
    );
    expect(screen.queryByLabelText("Items per page")).toBeNull();

    const onPageSizeChange = mock();
    rerender(
      <Pagination
        page={1}
        pageSize={5}
        total={8}
        onPageChange={mock()}
        onPageSizeChange={onPageSizeChange}
      />
    );
    await user.selectOptions(screen.getByLabelText("Items per page"), "10");
    expect(onPageSizeChange).toHaveBeenCalledWith(10);
  });
});
