import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis } from "recharts";
import { bytes } from "./format";

export default function TrafficChart({data,labels,reducedMotion}:{data:{time:string;actual:number;baseline?:number}[];labels:string[];reducedMotion:boolean}) {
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
