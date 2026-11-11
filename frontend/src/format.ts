const collectorLabels: Record<string, string> = {
  fixture: "Demo data (fixture)",
  pcap: "PCAP file import",
  flow: "Flow log import",
  netflow: "NetFlow receiver",
  none: "Not configured",
};

export const collectorLabel = (value: string, pcapStreaming = false) =>
  value === "pcap" && pcapStreaming
    ? "Local adapter capture (partial visibility)"
    : collectorLabels[value] ?? value;


const storageLabels: Record<string, string> = {
  memory: "In memory (lost on restart)",
  sqlite: "SQLite (saved to disk)",
};

export const storageLabel = (value: string) =>
  storageLabels[value] ?? value;

export const bytes = (value: number) =>
  value >= 1e9
    ? `${(value / 1e9).toFixed(1)} GB`
    : value >= 1e6
      ? `${(value / 1e6).toFixed(1)} MB`
      : `${(value / 1e3).toFixed(1)} KB`;
export const date = (value: string) => new Date(value).toLocaleString();
export function relativeTime(value: string) {
  const minutes = Math.max(
    0,
    Math.floor((Date.now() - new Date(value).getTime()) / 60000),
  );
  return minutes < 1
    ? "Just now"
    : minutes < 60
      ? `${minutes} mins ago`
      : `${Math.floor(minutes / 60)}h ago`;
}
export const ipAddress = (value: string) =>
  /^\d{1,3}(\.\d{1,3}){3}$/.test(value) || value.includes(":")
    ? value
    : "Not recorded";

export const riskTone = (risk: string) =>
  risk === "critical" ? "red" : risk === "high" ? "orange" : risk === "medium" ? "yellow" : "blue";

