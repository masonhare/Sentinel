import { useState } from "react";
import { useViewState } from "./viewState";
import type { ApiDevice } from "./api/types";
import { presenceLabel } from "./deviceInventory";
import { date } from "./format";
import { applyAuth } from "./api";

export default function DeviceIdentity({ device }: { device: ApiDevice }) {
  const [label, setLabel] = useViewState(`identity.label.${device.deviceId}`, device.nameSource === "manual" ? device.name : "");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  async function save() {
    setBusy(true); setMessage("");
    try {
      const result = await fetch(
        "/api/live/learning/label",
        applyAuth({
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ deviceId: device.deviceId, name: label }),
        }),
      );
      if (!result.ok) throw new Error((await result.json()).error || "Label could not be saved");
      setMessage(label.trim() ? "Device label saved." : "Using discovered name.");
      window.dispatchEvent(new Event("sentinel-device-updated"));
    } catch(e) { setMessage(e instanceof Error ? e.message : "Label could not be saved"); }
    finally { setBusy(false); }
  }
  return <div className="identity-details">
    {device.inventorySource === "active discovery" && <p>Found by active discovery. No captured traffic has been recorded for this device.</p>}
    <p>Presence: <strong>{presenceLabel(device.status)}</strong>. {device.statusReason}</p>
    {device.lastTrafficAt && <p>Last captured packet sent: {date(device.lastTrafficAt)}</p>}
    {device.lastRespondedAt && <p>Last discovery response: {date(device.lastRespondedAt)}</p>}
    {device.presenceCheckedAt && <p>Last presence check: {date(device.presenceCheckedAt)}</p>}
    <p>Name source: {device.nameSource || "IP address fallback"}. Categories use explicit protocol/hardware rules; hostname inference does not establish an exact model.</p>
    {!!device.relatedAddresses?.length && <p>Other addresses with matching MAC evidence: {device.relatedAddresses.join(", ")}. Address-specific histories remain separate.</p>}
    {!!device.sharedMacAddresses?.length && <p>Shared bridge/proxy MAC evidence: {device.sharedMacAddresses.join(", ")}. This is not treated as an endpoint identity.</p>}
    <p>Device type: <strong>{device.identification?.category || (device.type === "Device" ? "Unknown device" : device.type)}</strong>{device.identification && ` · ${device.identification.confidence}`}</p>
    {device.identification?.reason && <p>{device.identification.reason}</p>}
    <p>Model: <strong>{device.identification?.model || device.fingerprint?.model || "Not advertised"}</strong> · Manufacturer: {device.identification?.manufacturer || device.fingerprint?.manufacturer || "Not established"}</p>
    <p>Network-interface vendor: {device.vendor || "Unknown"}</p>
    {device.currentLocalHost && <p>This address is currently assigned to this computer. Its MAC comes from the operating system's interface list.</p>}
    {!!device.historicalMacAddresses?.length && <p>Older MAC associations at this address: {device.historicalMacAddresses.join(", ")}. These are historical evidence, not the current interface MAC.</p>}
    {device.identityWarnings?.map(warning => <p key={warning}>{warning}</p>)}
    <p>Responding TCP services: {device.openPorts?.join(", ") || "None recorded"}{device.identificationChecked && !device.identificationChecked.startsWith("0001") ? ` · checked ${date(device.identificationChecked)}` : ""}</p>
    {device.identification?.evidence.map((item, index) => <p key={`type-${index}`}>{item}</p>)}
    {device.fingerprint && <div>
      <p>Fingerprint source: {device.fingerprint.engine}</p>
      {device.fingerprint.manufacturer && <p>Advertised manufacturer: {device.fingerprint.manufacturer}</p>}
      {device.fingerprint.model && <p>Advertised model: {device.fingerprint.model}</p>}
      {device.fingerprint.error && <p role="status">{device.fingerprint.error}</p>}
      {!!device.fingerprint.services?.length && <div className="table-wrap"><table><thead><tr><th>Port</th><th>Service</th><th>Product/version</th><th>Evidence</th></tr></thead><tbody>{device.fingerprint.services.map(service => <tr key={`${service.protocol}-${service.port}`}><td>{service.protocol}/{service.port}</td><td>{service.name}</td><td>{[service.product, service.version].filter(Boolean).join(" ") || "Unknown"}</td><td>{service.extra}</td></tr>)}</tbody></table></div>}
      {device.fingerprint.evidence?.map((item, index) => <p key={index}>{item}</p>)}
    </div>}
    <div className="learning-controls"><label>Device label <input maxLength={100} value={label} onChange={e => setLabel(e.target.value)} placeholder="e.g. Living room TV" /></label><button disabled={busy} onClick={() => void save()}>Save label</button></div>
    <small>Leave blank and save to restore the discovered name. Labels are stored in the live database.</small>
    {message && <p role="status">{message}</p>}
  </div>;
}
