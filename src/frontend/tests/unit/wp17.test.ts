import { describe, expect, it } from "bun:test";
import { AxiosError, AxiosHeaders } from "axios";
import { fieldErrors, TAKEN_MESSAGE } from "@/lib/accountFields";
import { AGENT_NAME_TAKEN, agentNameTaken } from "@/lib/agents";
import { connectionOption, NOT_PASSED_WARNING, ONLY_TESTED_HINT } from "@/lib/aiSettings";

function axiosError(status: number, data: unknown) {
  return new AxiosError("failed", String(status), undefined, undefined, {
    status, statusText: "", headers: {}, config: { headers: new AxiosHeaders() }, data,
  });
}

// PRD AS-1 (WP-17): a taken email or ID comes back as a 422 located in the
// body, and the form shows it under its field.
describe("fieldErrors", () => {
  const taken = (field: string) => ({ type: "value_error", loc: ["body", field], msg: TAKEN_MESSAGE, input: "x" });
  const cases: { name: string; err: unknown; want: { field: string; message: string }[] }[] = [
    { name: "email taken", err: axiosError(422, { detail: [taken("email")] }), want: [{ field: "email", message: TAKEN_MESSAGE }] },
    {
      name: "email and ID taken",
      err: axiosError(422, { detail: [taken("email"), taken("id_number")] }),
      want: [{ field: "email", message: TAKEN_MESSAGE }, { field: "id_number", message: TAKEN_MESSAGE }],
    },
    { name: "a field the forms do not have", err: axiosError(422, { detail: [taken("role")] }), want: [] },
    { name: "a query error", err: axiosError(422, { detail: [{ loc: ["query", "email"], msg: "m" }] }), want: [] },
    { name: "a plain 422 detail", err: axiosError(422, { detail: "Invalid." }), want: [] },
    { name: "another status", err: axiosError(409, { detail: [taken("email")] }), want: [] },
    { name: "not from axios", err: new Error("boom"), want: [] },
  ];
  for (const c of cases) it(c.name, () => expect(fieldErrors(c.err)).toEqual(c.want as never));

  it("uses the API's words", () => expect(TAKEN_MESSAGE).toBe("Already used by another account"));
});

// Agent names are unique per scope (WP-17): the 409 goes under Name.
describe("agentNameTaken", () => {
  const cases: { name: string; err: unknown; want: string | null }[] = [
    ...AGENT_NAME_TAKEN.map((msg) => ({ name: msg, err: axiosError(409, { detail: msg }) as unknown, want: msg as string | null })),
    { name: "another 409", err: axiosError(409, { detail: "This agent is used by 2 tasks." }), want: null },
    { name: "same words on another status", err: axiosError(400, { detail: AGENT_NAME_TAKEN[0] }), want: null },
    { name: "not from axios", err: new Error("boom"), want: null },
  ];
  for (const c of cases) it(c.name, () => expect(agentNameTaken(c.err)).toBe(c.want));
});

// PRD flow 9 (D-043 Q-c): only a Connected connection can be chosen.
describe("connectionOption", () => {
  const cases = [
    { name: "connected", status: "connected" as const, want: { label: "OpenAI", disabled: false } },
    { name: "not tested", status: "not_tested" as const, want: { label: "OpenAI (Not tested)", disabled: true } },
    { name: "unreachable", status: "unreachable" as const, want: { label: "OpenAI (Unreachable)", disabled: true } },
  ];
  for (const c of cases) it(c.name, () => expect(connectionOption({ name: "OpenAI", status: c.status })).toEqual(c.want));

  it("says why in the plan's words", () => {
    expect(ONLY_TESTED_HINT).toBe("Only a connection that passed its test can serve models. Test it in the table above.");
    expect(NOT_PASSED_WARNING).toBe("This connection has not passed its last test.");
  });
});
