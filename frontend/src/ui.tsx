import type { ReactNode } from "react";
import { useEffect, useRef } from "react";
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
export function Badge({
  children,
  tone = "muted",
}: {
  children: ReactNode;
  tone?: string;
}) {
  return <span className={`badge ${tone}`}>{children}</span>;
}
export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>;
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
    dialog?.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog
      ref={ref}
      className="panel modal"
      aria-label="Review finding"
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
export function Chart({
  data,
  labels = ["00:00", "12:00", "23:59"],
}: {
  data: { time: string; actual: number; baseline?: number }[];
  labels?: string[];
}) {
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
              isAnimationActive={false}
              stroke="#64748b"
              strokeDasharray="4 5"
              fill="#263746"
              fillOpacity={0.25}
            />
            <Area
              dataKey="actual"
              isAnimationActive={false}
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
