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
    const primary = members.find(d => /^\d+\./.test(d.deviceId)) || members[0];
    if (members.length === 1) return primary;
    const confidence = ["unknown", "hostname inference", "service inference", "corroborated", "advertised", "local system"];
    const best = [...members].sort((a,b) => confidence.indexOf(b.identification?.confidence || "unknown") - confidence.indexOf(a.identification?.confidence || "unknown"))[0];
    const named = members.find(d => d.nameSource === "manual") || members.find(d => d.nameSource === "local-host") || primary;
    return {...primary,
      name: named.name,
      nameSource: named.nameSource,
      identification: best.identification,
      type: best.type,
      relatedAddresses: members.filter(d => d.deviceId !== primary.deviceId).map(d => d.deviceId),
      totalBytes: members.reduce((n,d) => n+d.totalBytes,0),
      totalConnections: members.reduce((n,d) => n+d.totalConnections,0),
      openChangeCount: members.reduce((n,d) => n+d.openChangeCount,0),
      lastSeen: members.reduce((latest,d) => d.lastSeen > latest ? d.lastSeen : latest, primary.lastSeen),
    };
  });
}
