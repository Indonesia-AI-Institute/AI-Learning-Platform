import { describe, expect, it } from "bun:test";

import {
  CLASSIFIER_OPTIONS, ICAP_LEVEL_STYLES, levelBadge, levelName, MSG_CHOOSE_LEVEL, MSG_REVISION_REASON,
  PENDING_BADGE, revisionError, statusTone,
} from "@/lib/icap";
import type { IcapLevel, IcapStatus } from "@/types/icap.types";

describe("levelName and levelBadge (PRD p.25)", () => {
  const cases: { name: string; level: IcapLevel | null; label: string; badge: string }[] = [
    { name: "interactive", level: "interactive", label: "Interactive", badge: "bg-[#F3E6F2] text-[#5A1B57]" },
    { name: "constructive", level: "constructive", label: "Constructive", badge: "bg-[#E6ECDA] text-[#4A5A30]" },
    { name: "active", level: "active", label: "Active", badge: "bg-[#F6E7BF] text-[#6B4A00]" },
    { name: "passive", level: "passive", label: "Passive", badge: "bg-[#EDE8ED] text-[#55505A]" },
    { name: "no level yet reads Pending", level: null, label: "Pending", badge: PENDING_BADGE },
  ];
  for (const c of cases) {
    it(c.name, () => {
      expect(levelName(c.level)).toBe(c.label);
      expect(levelBadge(c.level)).toBe(c.badge);
    });
  }
});

describe("the fixed orders", () => {
  const cases = [
    { name: "revision radios go Interactive to Passive (I-9)", got: ICAP_LEVEL_STYLES.map((l) => l.name), want: ["Interactive", "Constructive", "Active", "Passive"] },
    { name: "classifier filter is All, AI, Teacher", got: CLASSIFIER_OPTIONS.map((o) => o.value), want: ["all", "ai", "teacher"] },
  ];
  for (const c of cases) it(c.name, () => expect(c.got).toEqual(c.want));
});

describe("statusTone", () => {
  const cases: { name: string; status: IcapStatus; dot: string }[] = [
    { name: "Ready is green", status: "Ready", dot: "bg-[#788C5D]" },
    { name: "Pending is amber", status: "Pending", dot: "bg-[#C08A1A]" },
  ];
  for (const c of cases) it(c.name, () => expect(statusTone(c.status).dot).toBe(c.dot));
});

describe("revisionError (PRD Revision rules)", () => {
  const cases: { name: string; level: IcapLevel | ""; reason: string; want: string | null }[] = [
    { name: "no level", level: "", reason: "A good long reason.", want: MSG_CHOOSE_LEVEL },
    { name: "empty reason", level: "active", reason: "", want: MSG_REVISION_REASON },
    { name: "9 characters", level: "active", reason: "123456789", want: MSG_REVISION_REASON },
    { name: "10 characters", level: "active", reason: "1234567890", want: null },
    { name: "spaces do not count", level: "active", reason: "   12345678   ", want: MSG_REVISION_REASON },
    { name: "500 characters", level: "passive", reason: "x".repeat(500), want: null },
    { name: "501 characters", level: "passive", reason: "x".repeat(501), want: MSG_REVISION_REASON },
    { name: "emoji count as one character each", level: "interactive", reason: "🙂".repeat(10), want: null },
  ];
  for (const c of cases) it(c.name, () => expect(revisionError(c.level, c.reason)).toBe(c.want));
});
