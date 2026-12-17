import { describe, expect, it } from "bun:test";

import { sourceHost } from "@/components/chat/ChatSources";

// Only http(s) links are shown under a reply (D-035).
describe("sourceHost", () => {
  const cases = [
    { name: "https", url: "https://en.wikipedia.org/wiki/Force", want: "en.wikipedia.org" },
    { name: "drops www", url: "http://www.britannica.com/a", want: "britannica.com" },
    { name: "javascript", url: "javascript:alert(1)", want: null },
    { name: "data", url: "data:text/html,hi", want: null },
    { name: "not a URL", url: "wikipedia", want: null },
  ];
  for (const c of cases) it(c.name, () => expect(sourceHost(c.url)).toBe(c.want));
});
