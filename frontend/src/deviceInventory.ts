import type { ApiDevice } from "./api/types";

// Presentation only: address-specific observations, baselines and findings stay intact.
export function inventoryRows<T extends ApiDevice>(devices: T[], groupAddresses: boolean): T[] {
  const rows = devices.filter(d => d.deviceId !== "0.0.0.0" && d.deviceId !== "::");
  if (!groupAddresses) return rows;
  const groups = new Map<string, T[]>();
  for (const d of rows) {
    const key = d.identityGroup || d.deviceId;
    groups.set(key, [...(groups.get(key) || []), d]);
  }
  return [...groups.values()].map(members => {
    const primary = members.find(d => d.currentLocalHost && /^\d+\./.test(d.deviceId)) || members.find(d => d.currentLocalHost) || members.find(d => /^\d+\./.test(d.deviceId)) || members[0];
    if (members.length === 1) return primary;
    const confidence = ["unknown", "hostname inference", "service inference", "corroborated", "advertised", "historical local system", "local system"];
    const best = [...members].sort((a,b) => confidence.indexOf(b.identification?.confidence || "unknown") - confidence.indexOf(a.identification?.confidence || "unknown"))[0];
    const presence = [...members].sort((a,b) => {
      const ranks = ["unknown", "offline", "inactive", "unreachable", "online"];
      return ranks.indexOf(b.status)-ranks.indexOf(a.status);
    })[0];
    const named = members.find(d => d.nameSource === "manual") || members.find(d => d.nameSource === "local-host") || (primary.name !== primary.deviceId ? primary : members.find(d => d.name && d.name !== d.deviceId)) || primary;
    return {...primary,
      macAddresses: [...new Set(members.flatMap(d => d.macAddresses || []))],
      status: presence.status,
      statusReason: presence.statusReason,
      lastTrafficAt: members.map(d => d.lastTrafficAt || "").sort().at(-1),
      lastRespondedAt: members.map(d => d.lastRespondedAt || "").sort().at(-1),
      presenceCheckedAt: members.map(d => d.presenceCheckedAt || "").sort().at(-1),
      name: named.name,
      nameSource: named.nameSource,
      identification: best.identification,
      type: best.type,
      relatedAddresses: members.filter(d => d.deviceId !== primary.deviceId).map(d => d.deviceId),
      historicalMacAddresses: [...new Set(members.flatMap(d => d.historicalMacAddresses || []))],
      identityWarnings: [...new Set(members.flatMap(d => (d.identityWarnings || []).map(warning => `${d.deviceId}: ${warning}`)))],
      totalBytes: members.reduce((n,d) => n+d.totalBytes,0),
      totalConnections: members.reduce((n,d) => n+d.totalConnections,0),
      openChangeCount: members.reduce((n,d) => n+d.openChangeCount,0),
      lastSeen: members.reduce((latest,d) => d.lastSeen > latest ? d.lastSeen : latest, primary.lastSeen),
    };
  });
}

export const deviceGroups = ["Computers", "Mobile devices", "Network equipment", "Printers & scanners", "Media & entertainment", "Storage & servers", "IoT", "Unknown"];
export function deviceGroup(d: ApiDevice): string {
  const group = d.identification?.group;
  if (group === "Laptops" || d.type === "Laptop") return "Computers";
  return group && deviceGroups.includes(group) ? group : d.type === "IoT" ? "IoT" : "Unknown";
}
export function presenceLabel(status: string): string {
  return ({online:"Online", inactive:"Not recently seen", unreachable:"Not responding", unknown:"Unverified", offline:"Offline"} as Record<string,string>)[status] || "Unverified";
}
