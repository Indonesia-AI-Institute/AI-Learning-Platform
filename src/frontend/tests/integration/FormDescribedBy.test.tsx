import { describe, it, expect } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useForm } from "react-hook-form";
import {
  Form, FormControl, FormDescription, FormField, FormItem, FormLabel, FormMessage,
} from "@/components/ui/form";

// axe aria-valid-attr-value (WP-13b): FormControl pointed aria-describedby at
// a description id even when the field had no FormDescription.
function Field({ described }: { described: boolean }) {
  const form = useForm({ defaultValues: { name: "" } });
  return (
    <Form {...form}>
      <form onSubmit={form.handleSubmit(() => {})}>
        <FormField
          control={form.control}
          name="name"
          rules={{ required: "Name is required." }}
          render={({ field }) => (
            <FormItem>
              <FormLabel>Name</FormLabel>
              <FormControl><input {...field} /></FormControl>
              {described && <FormDescription>2 to 100 characters.</FormDescription>}
              <FormMessage />
            </FormItem>
          )}
        />
        <button type="submit">Save</button>
      </form>
    </Form>
  );
}

const ids = (el: HTMLElement) => (el.getAttribute("aria-describedby") ?? "").split(" ").filter(Boolean);

const cases = [
  { name: "no description, no error: nothing to point at", described: false, submit: false, want: [] as string[] },
  { name: "description only", described: true, submit: false, want: ["2 to 100 characters."] },
  { name: "error only", described: false, submit: true, want: ["Name is required."] },
  { name: "description and error", described: true, submit: true, want: ["2 to 100 characters.", "Name is required."] },
];

describe("FormControl aria-describedby", () => {
  for (const c of cases) {
    it(c.name, async () => {
      render(<Field described={c.described} />);
      const input = screen.getByLabelText("Name");
      if (c.submit) {
        await userEvent.setup().click(screen.getByRole("button", { name: "Save" }));
        await screen.findByText("Name is required.");
      }
      await waitFor(() => {
        const texts = ids(input).map((id) => document.getElementById(id)?.textContent);
        expect(texts).toEqual(c.want);
      });
    });
  }
});
