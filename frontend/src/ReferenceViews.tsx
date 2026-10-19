import { useViewState } from "./viewState";
import { Badge, Icon, Panel } from "./ui";

// Values in these views come from the design reference, not network telemetry.
const mapNodes = [
  {
    id: "laptop-a",
    name: "Laptop A",
    icon: "devices",
    tone: "yellow",
    ip: "192.168.1.15",
    risk: "MODERATE (45%)",
    peers: [
      "95.213.14.88 (Unrecognized / RU)",
      "192.168.1.1 (Gateway)",
      "192.168.1.100 (Printer)",
    ],
  },
  {
    id: "phone-b",
    name: "Phone B",
    icon: "phone",
    tone: "green",
    ip: "Not shown in reference",
    risk: "NO SAMPLE DEVIATION",
    peers: ["192.168.1.1 (Gateway)"],
  },
  {
    id: "thermostat",
    name: "Thermostat",
    icon: "thermometer",
    tone: "orange",
    ip: "192.168.1.42",
    risk: "SAMPLE VOLUME DEVIATION",
    peers: ["192.168.1.1 (Gateway)"],
  },
];

export function ReferenceMap({ search }: { search: string }) {
  const [selected, setSelected] = useViewState("preview.map.selected", mapNodes[0]);
  return (
    <div className="reference-map">
      <section className="reference-map-main">
        <h2>S-O_LAN_01 Topology</h2>
        <Panel className="reference-topology">
          <svg
            className="topology-lines"
            viewBox="0 0 600 600"
            preserveAspectRatio="none"
            aria-hidden="true"
          >
            <path d="M300 118V312" strokeDasharray="4 5" />
            <path d="M150 149H450" />
            <path d="M300 365V498" strokeDasharray="4 5" />
          </svg>
          <div className="reference-gateway">
            <span className="node-icon blue">
              <Icon name="globe" size={25} />
            </span>
            <strong>Router/Gateway</strong>
            <small>192.168.1.1</small>
          </div>
          <div className="reference-nodes">
            {mapNodes.map((node) => (
              <button
                key={node.id}
                className={`reference-node ${node.tone} ${selected.id === node.id ? "selected-node" : ""}`}
                aria-pressed={selected.id === node.id}
                onClick={() => setSelected(node)}
                style={{
                  opacity:
                    search &&
                    !`${node.name} ${node.ip}`
                      .toLowerCase()
                      .includes(search.toLowerCase())
                      ? 0.3
                      : 1,
                }}
              >
                <span className="node-icon">
                  <Icon name={node.icon} size={24} />
                </span>
                <strong>{node.name}</strong>
                <span className={`dot ${node.tone}`} />
              </button>
            ))}
          </div>
          <div className="reference-probe">
            <span className="node-icon blue">
              <Icon name="eye" size={25} />
            </span>
            <strong>Sentinel Probe</strong>
            <small>SPAN-Port v2</small>
          </div>
          <div className="reference-pipeline">
            <div>
              <span>
                <Icon name="database" />
              </span>
              <small>Database</small>
            </div>
            <span className="pipeline-arrow">→</span>
            <div>
              <span className="blue">
                <Icon name="analysis" />
              </span>
              <small>AI Engine</small>
            </div>
          </div>
        </Panel>
      </section>
      <aside className="reference-node-details" key={selected.id}>
        <h2>Node Details</h2>
        <div className="reference-node-heading">
          <span className={`node-icon ${selected.tone}`}>
            <Icon name={selected.icon} />
          </span>
          <div>
            <strong>{selected.name}</strong>
            <p className="mono">IP: {selected.ip}</p>
          </div>
        </div>
        <hr />
        <h3>ACTIVE CONNECTIONS</h3>
        <ul className="mono">
          {selected.peers.map((peer, i) => (
            <li
              className={
                i === 0 && selected.id === "laptop-a" ? "primary-peer" : ""
              }
              key={peer}
            >
              {peer}
            </li>
          ))}
        </ul>
        <hr />
        <h3>BEHAVIORAL SCORE CARD</h3>
        <div className="risk-row">
          <span>Overall Risk:</span>
          <strong className={`mono ${selected.tone}`}>{selected.risk}</strong>
        </div>
        <p>
          {selected.id === "laptop-a"
            ? "Deviation detected in active hour limits and outbound payload averages."
            : selected.id === "thermostat"
              ? "Traffic volume differs from the sample baseline."
              : "No behavioral deviation is shown for this sample node."}
        </p>
      </aside>
    </div>
  );
}

export function ReferenceAnalysis() {
  return (
    <div className="reference-analysis">
      <div className="analysis-comparison">
        <Panel>
          <h3>NORMAL BASELINE PROFILE</h3>
          <p>Active hour bound: 08:00 - 22:00</p>
          <p>Expected payload: ~450 MB / day</p>
          <p>Protocol mix: HTTPS, DNS, ARP</p>
        </Panel>
        <div className="delta orange">
          <Icon name="arrow" />
          <small>DELTA</small>
        </div>
        <Panel>
          <h3 className="orange">CURRENT OBSERVED PATTERN</h3>
          <p>
            <strong>Active out-of-bounds: 03:14 AM</strong>
          </p>
          <p>
            <strong>Outbound payload: 2.1 GB (+450%)</strong>
          </p>
          <p>
            <strong>Protocol mix: FTP, SSH tunnel</strong>
          </p>
        </Panel>
      </div>
      <Panel
        title="Change Detection Timeline (7 Days)"
        className="reference-change-timeline"
      >
        <div className="day-timeline">
          {["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"].map((day, i) => (
            <div key={day}>
              <p>{day}</p>
              <span
                className={`day-dot ${["muted", "blue", "muted", "orange", "blue", "muted", "yellow"][i]}`}
              >
                {[0, 1, 0, 3, 1, 0, 2][i] || ""}
              </span>
            </div>
          ))}
        </div>
      </Panel>
      <div className="two-columns analysis-bottom">
        <Panel title="Detailed Protocol Shift">
          <p className="mono">HTTPS (443): baseline 95% // current 30%</p>
          <p className="mono orange">FTP (21): baseline 0% // current 55%</p>
          <p className="mono orange">SSH (22): baseline 1% // current 15%</p>
        </Panel>
        <Panel className="explanation reference-ai">
          <div className="reference-ai-heading">
            <span className="orange">
              <Icon name="sparkles" size={18} />
            </span>
            <h2>AI Baseline explanation</h2>
            <Badge tone="blue">BETA</Badge>
          </div>
          <p>
            "Device Laptop A is behaving differently from its historical
            patterns. Its traffic increased substantially (+450% above baseline)
            during normal quiet hours (03:14 AM) and communicated with
            destination IP 95.213.14.88 which was not previously observed on
            this network segment."
          </p>
        </Panel>
      </div>
    </div>
  );
}
