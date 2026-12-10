import { describe, it, expect } from "bun:test";
import { cn } from "@/lib/utils";

// clsx joins and filters; tailwind-merge keeps the last of two classes in
// the same slot (property, breakpoint and pseudo-class).
describe("cn", () => {
  const base = "h-7 w-full rounded-md border px-2 py-0.5 text-sm";
  const cases: { name: string; args: Parameters<typeof cn>; want: string }[] = [
    { name: "plain strings joined", args: ["a", "b", "c"], want: "a b c" },
    { name: "falsy values dropped", args: ["a", false, null, undefined, "", 0, "b"], want: "a b" },
    { name: "conflicting padding: last wins", args: ["px-2", "px-4"], want: "px-4" },
    { name: "conflicting colour: last wins", args: ["text-red-500", "text-blue-500"], want: "text-blue-500" },
    { name: "non-conflicting classes kept", args: ["px-2 py-1", "text-sm"], want: "px-2 py-1 text-sm" },
    { name: "object syntax", args: ["base", { active: true, disabled: false }], want: "base active" },
    { name: "arrays flattened", args: [["a", "b"], "c"], want: "a b c" },
    // A base style overridden by a conditional variant further down.
    { name: "later conditional override wins", args: ["bg-gray-100", true && "bg-red-500"], want: "bg-red-500" },
    { name: "no input", args: [], want: "" },
    { name: "only falsy input", args: [false, null, undefined], want: "" },
    // The dashboards' grids rely on a later sm:/lg: class winning at the
    // same breakpoint, and on different breakpoints being kept.
    { name: "same breakpoint: last wins", args: ["sm:grid-cols-2", "sm:grid-cols-4"], want: "sm:grid-cols-4" },
    { name: "different breakpoints kept", args: ["grid-cols-1", "sm:grid-cols-2", "lg:grid-cols-4"], want: "grid-cols-1 sm:grid-cols-2 lg:grid-cols-4" },
    { name: "same pseudo-class: last wins", args: ["hover:bg-red-500", "hover:bg-blue-500"], want: "hover:bg-blue-500" },
    { name: "bare utility and its hover: kept", args: ["bg-red-500", "hover:bg-blue-500"], want: "bg-red-500 hover:bg-blue-500" },
    { name: "arbitrary values for one property", args: ["w-[100px]", "w-[200px]"], want: "w-[200px]" },
    // ui/input.tsx's cn(base, className): pr-10 overrides only the right
    // padding, so px-2 stays (dropping it would lose the left padding)...
    { name: "caller pr- keeps base px-", args: [base, "pr-10"], want: "h-7 w-full rounded-md border px-2 py-0.5 text-sm pr-10" },
    // ...while a full x-axis override replaces it.
    { name: "caller px- replaces base px-", args: [base, "px-10"], want: "h-7 w-full rounded-md border py-0.5 text-sm px-10" },
    { name: "nested arrays with objects", args: [["a", ["b", { c: true, d: false }]], "e"], want: "a b c e" },
  ];
  for (const c of cases) {
    it(c.name, () => expect(cn(...c.args)).toBe(c.want));
  }
});
