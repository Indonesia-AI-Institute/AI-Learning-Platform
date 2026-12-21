// PRD p.35 "Session expired: return to sign-in, then back to the same
// page" (WP-13). The page travels as ?next= on /login and /set-password;
// only a path on this site is ever followed, so a crafted link cannot send
// a user elsewhere after they sign in.

const NEVER_RETURN_TO = ["/login", "/register", "/set-password", "/account-status", "/setup"];

/** The path to open after sign-in, or null when `raw` is not a safe same-site path. */
export function safeNext(raw: string | null | undefined): string | null {
  if (!raw || !raw.startsWith("/") || raw.startsWith("//") || raw.startsWith("/\\")) return null;
  // Control characters and backslashes have no place in an app path, and
  // some browsers read "\" as "/".
  if (/[\\\u0000-\u001f\u007f]/.test(raw)) return null;
  const path = raw.split(/[?#]/)[0];
  if (NEVER_RETURN_TO.some((p) => path === p || path.startsWith(p + "/"))) return null;
  return raw;
}

/** /login, with ?next= when `current` (a path with its query) is worth returning to. */
export function loginPathFor(current: string): string {
  const next = safeNext(current);
  return next && next !== "/" ? `/login?next=${encodeURIComponent(next)}` : "/login";
}

/** The ?next= of the current address, checked, or null. */
export function nextFromLocation(search: string): string | null {
  return safeNext(new URLSearchParams(search).get("next"));
}
