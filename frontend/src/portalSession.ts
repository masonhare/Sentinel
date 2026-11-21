export type PortalIdentity = { id: string; name: string; email: string };
let session: { user: PortalIdentity; csrf: string; workspace: string; role: string } | undefined;
export function portalSession() { return session; }
export function setPortalSession(value: typeof session) { session = value; }
export function invitationToken(value: string) {
  try { return new URL(value).searchParams.get("invite") || value.trim(); } catch { return value.trim(); }
}
