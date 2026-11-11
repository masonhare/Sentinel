import type { ReactNode } from "react";
import { useEffect, useId, useRef, useState, useSyncExternalStore } from "react";
import { bytes } from "./format";
import {
  Area,
  AreaChart,
  CartesianGrid,
  ResponsiveContainer,
  Tooltip,
  XAxis,
} from "recharts";

const paths: Record<string, ReactNode> = {
  phone: (
    <>
      <rect x="6" y="2" width="12" height="20" rx="2" />
      <path d="M11 18h2" />
    </>
  ),
  thermometer: (
    <>
      <path d="M9 14V5a3 3 0 0 1 6 0v9a5 5 0 1 1-6 0Z" />
      <path d="M12 8v9" />
    </>
  ),
  sparkles: (
    <>
      <path d="m12 3 2 6 6 3-6 2-2 7-2-7-6-2 6-3zM20 2v4m-2-2h4M4 17v4m-2-2h4" />
    </>
  ),
  shield: (
    <>
      <path d="M12 3 4 6v6c0 5 8 9 8 9s8-4 8-9V6z" />
      <path d="M12 8v6m0 3h.01" />
    </>
  ),
  dashboard: (
    <>
      <rect x="3" y="3" width="7" height="7" />
      <rect x="14" y="3" width="7" height="7" />
      <rect x="3" y="14" width="7" height="7" />
      <rect x="14" y="14" width="7" height="7" />
    </>
  ),
  devices: (
    <>
      <rect x="4" y="4" width="16" height="12" rx="2" />
      <path d="m4 16-2 4h20l-2-4" />
    </>
  ),
  alerts: (
    <>
      <path d="M6 9a6 6 0 0 1 12 0c0 7 3 7 3 9H3c0-2 3-2 3-9m4 12h4M3 5l-1 5m19-5 1 5" />
    </>
  ),
  map: (
    <>
      <path d="M4 3v17h17M7 16l5-5 5 2 4-6" />
      <circle cx="12" cy="11" r="2" />
      <circle cx="17" cy="13" r="2" />
    </>
  ),
  analysis: (
    <>
      <path d="M9 3a3 3 0 0 0-4 3 3 3 0 0 0-2 5 4 4 0 0 0 2 7 3 3 0 0 0 4 3m6-18a3 3 0 0 1 4 3 3 3 0 0 1 2 5 4 4 0 0 1-2 7 3 3 0 0 1-4 3M9 3v18m6-18v18M6 9h3m6 6h4m-9-3h4" />
    </>
  ),
  settings: (
    <>
      <path d="m9 3-1 3-3 1-2 5 2 5 3 1 1 3h6l1-3 3-1 2-5-2-5-3-1-1-3z" />
      <circle cx="12" cy="12" r="3" />
    </>
  ),
  search: (
    <>
      <circle cx="10" cy="10" r="6" />
      <path d="m15 15 6 6" />
    </>
  ),
  globe: (
    <>
      <circle cx="12" cy="12" r="9" />
      <ellipse cx="12" cy="12" rx="4" ry="9" />
      <path d="M3 12h18" />
    </>
  ),
  filter: <path d="M3 4h18l-7 8v7l-4 2v-9z" />,
  eye: (
    <>
      <path d="M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z" />
      <circle cx="12" cy="12" r="3" />
    </>
  ),
  arrow: <path d="m9 5 7 7-7 7" />,
  database: (
    <>
      <ellipse cx="12" cy="5" rx="8" ry="3" />
      <path d="M4 5v14c0 4 16 4 16 0V5M4 12c0 4 16 4 16 0" />
    </>
  ),
  activity: (
    <polyline points="22 12 18 12 15 21 9 3 6 12 2 12" />
  ),
};
export function Icon({ name, size = 19 }: { name: string; size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {paths[name] || paths.devices}
    </svg>
  );
}
export function Panel({
  title,
  children,
  className = "",
}: {
  title?: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={`panel ${className}`}>
      {title && <h2>{title}</h2>}
      {children}
    </section>
  );
}
export function DeviceStatusWheel({ online, anomalous, offline, unit = "devices" }: { online: number; anomalous: number; offline: number; unit?: string }) {
  const maskId = useId();
  const total = online + anomalous + offline;
  let offset = 0;
  return <svg className="status-wheel" viewBox="0 0 120 120" role="img" aria-label={`${total} ${unit}: ${online} online without open findings, ${anomalous} anomalous, ${offline} not recently seen or unverified`} key={`${online}-${anomalous}-${offline}`}>
    <defs><mask id={maskId}><circle className="wheel-reveal" cx="60" cy="60" r="45" fill="none" stroke="white" strokeWidth="17" pathLength="100" strokeDasharray="100" transform="rotate(-90 60 60)" /></mask></defs>
    <circle cx="60" cy="60" r="45" fill="none" stroke="#25323c" strokeWidth="15" />
    <g mask={`url(#${maskId})`} transform="rotate(-90 60 60)">
      {[online, anomalous, offline].map((count, index) => {
        const length = total ? count / total * 100 : 0;
        const start = offset; offset += length;
        return <circle key={index} cx="60" cy="60" r="45" fill="none" stroke={["#0db98a", "#ff790a", "#64748b"][index]} strokeWidth="15" pathLength="100" strokeDasharray={`${length} ${100-length}`} strokeDashoffset={-start} />;
      })}
    </g>
  </svg>;
}

export function Badge({
  children,
  tone = "muted",
  title,
}: {
  children: ReactNode;
  tone?: string;
  title?: string;
}) {
  return (
    <span className={`badge ${tone}`} title={title}>
      {children}
    </span>
  );
}
export function Empty({
  children,
  action,
}: {
  children: ReactNode;
  action?: { label: string; onClick: () => void };
}) {
  return (
    <div className="empty">
      <div>{children}</div>
      {action && (
        <button type="button" className="empty-action" onClick={action.onClick}>
          {action.label}
        </button>
      )}
    </div>
  );
}
export function ReviewDialog({
  children,
  saving,
  onClose,
}: {
  children: ReactNode;
  saving: boolean;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    if (dialog && typeof dialog.showModal === "function") {
      try {
        dialog.showModal();
      } catch {
        dialog.setAttribute("open", "");
      }
    }
    const closeBtn = dialog?.querySelector<HTMLElement>("button.close");
    closeBtn?.focus();
    return () => {
      if (dialog && typeof dialog.close === "function") {
        try {
          dialog.close();
        } catch {
          dialog.removeAttribute("open");
        }
      }
    };
  }, []);

  const handleKeyDown = (e: React.KeyboardEvent<HTMLDialogElement>) => {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      if (!saving) onClose();
      return;
    }
    if (e.key === "Tab") {
      const dialog = ref.current;
      if (!dialog) return;
      const focusable = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
        )
      );
      if (focusable.length === 0) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];

      if (e.shiftKey) {
        if (document.activeElement === first) {
          e.preventDefault();
          last.focus();
        }
      } else {
        if (document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    }
  };

  return (
    <dialog
      ref={ref}
      role="dialog"
      aria-modal="true"
      className="panel modal"
      aria-label="Review finding"
      onKeyDown={handleKeyDown}
      onCancel={(e) => {
        e.preventDefault();
        if (!saving) onClose();
      }}
    >
      <button
        className="close"
        aria-label="Close review"
        onClick={onClose}
        disabled={saving}
      >
        ×
      </button>
      {children}
    </dialog>
  );
}
const motionQuery = "(prefers-reduced-motion: reduce)";
function subscribeMotion(listener: () => void) {
  const media = window.matchMedia(motionQuery);
  media.addEventListener("change", listener);
  return () => media.removeEventListener("change", listener);
}
function reducedMotionSnapshot() {
  return window.matchMedia(motionQuery).matches;
}

export function AnimatedMetric({ value }: { value: string | number }) {
  const text = String(value);
  const reduced = useSyncExternalStore(subscribeMotion, reducedMotionSnapshot, () => true);
  const [frame, setFrame] = useState({ text, progress: 0 });
  useEffect(() => {
    if (reduced) return;
    let request = 0;
    let began: number | undefined;
    const tick = (now: number) => {
      began ??= now;
      const progress = Math.min((now - began) / 650, 1);
      setFrame({ text, progress: 1 - (1 - progress) ** 3 });
      if (progress < 1) request = requestAnimationFrame(tick);
    };
    request = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(request);
  }, [text, reduced]);
  const progress = reduced ? 1 : frame.text === text ? frame.progress : 0;
  const displayed = text.replace(/\d+(?:\.\d+)?/g, match => {
    const decimals = match.includes(".") ? match.split(".")[1].length : 0;
    return (Number(match) * progress).toFixed(decimals);
  });
  return <span aria-label={text}><span aria-hidden="true">{displayed}</span></span>;
}

export function Chart({
  data,
  labels = ["00:00", "12:00", "23:59"],
}: {
  data: { time: string; actual: number; baseline?: number }[];
  labels?: string[];
}) {
  const reducedMotion = useSyncExternalStore(subscribeMotion, reducedMotionSnapshot, () => true);
  return (
    <>
      <div className="chart">
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart
            data={data}
            margin={{ top: 12, right: 0, left: 0, bottom: 0 }}
          >
            <CartesianGrid
              vertical={false}
              stroke="#202b34"
              strokeDasharray="3 5"
            />
            <XAxis hide dataKey="time" />
            <Tooltip
              contentStyle={{
                background: "#121a20",
                border: "1px solid #344452",
                color: "#e3e9ef",
              }}
              formatter={(v) => bytes(Number(v))}
            />
            <Area
              dataKey="baseline"
              isAnimationActive={!reducedMotion}
              animationDuration={800}
              animationEasing="ease-out"
              stroke="#64748b"
              strokeDasharray="4 5"
              fill="#263746"
              fillOpacity={0.25}
            />
            <Area
              dataKey="actual"
              isAnimationActive={!reducedMotion}
              animationBegin={120}
              animationDuration={1200}
              animationEasing="ease-out"
              stroke="#ff790a"
              strokeWidth={2}
              fill="#ff790a"
              fillOpacity={0.03}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>
      <div className="chart-labels">
        {labels.map((label) => (
          <span key={label}>{label}</span>
        ))}
      </div>
    </>
  );
}
