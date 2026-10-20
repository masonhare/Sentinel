import type { ApiDevice } from "./api/types";
import { inventoryRows } from "./deviceInventory.ts";

export function learningDevices<T extends { deviceId: string; approved: boolean }>(
  devices: ApiDevice[], profiles: T[], untrained: string[], aliases: Record<string, string> = {},
) {
  const canonical = (address: string) => {
    for (let i = 0; i < 16; i++) {
      const next = aliases[address];
      if (!next || next === address) break;
      address = next;
    }
    return address;
  };
  const needed = new Set(untrained.map(canonical));
  return inventoryRows(devices, true).map(device => {
    const addresses = [device.deviceId, ...(device.relatedAddresses || [])];
    const ids = new Set(addresses.map(canonical));
    const members = profiles.filter(profile => ids.has(profile.deviceId));
    return { device, addresses, profiles: members,
      needsBaseline: [...ids].some(id => needed.has(id)),
      unprofiledAddresses: addresses.filter(address => !members.some(profile => profile.deviceId === canonical(address))),
    };
  });
}
