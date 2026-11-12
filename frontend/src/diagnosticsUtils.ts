export function formatBytes(b: number): string {
  if (b === 0) return "0 B";
  if (b < 1024) return `${b} B`;
  const kb = b / 1024;
  if (kb < 1024) return `${kb.toFixed(1)} KB`;
  const mb = kb / 1024;
  if (mb < 1024) return `${mb.toFixed(1)} MB`;
  const gb = mb / 1024;
  return `${gb.toFixed(2)} GB`;
}

export function sanitizeWebhookUrl(url?: string): string {
  if (!url || !url.trim()) return "None configured (stdout log sink only)";
  try {
    const parsed = new URL(url);
    if (parsed.password) {
      parsed.password = "••••••••";
    }
    // Mask Slack/webhook path tokens if present
    if (parsed.pathname.includes("/services/")) {
      const parts = parsed.pathname.split("/");
      if (parts.length >= 4) {
        for (let i = 3; i < parts.length; i++) {
          if (parts[i].length > 4 && parts[i] !== "REDACTED") {
            parts[i] = parts[i].slice(0, 2) + "••••••••";
          }
        }
        parsed.pathname = parts.join("/");
      }
    }
    // Mask query params containing secrets/tokens
    const sensitive = ["token", "key", "secret", "auth", "api_key", "apikey", "webhook"];
    for (const [key, value] of parsed.searchParams) {
      if(value === "REDACTED") continue;
      if (sensitive.some((s) => key.toLowerCase().includes(s))) {
        parsed.searchParams.set(key, "••••••••");
      }
    }
    return decodeURI(parsed.toString());
  } catch {
    if (url.length > 24) {
      return url.slice(0, 16) + "••••••••" + url.slice(-4);
    }
    return url;
  }
}
