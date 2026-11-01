import {presets} from "./presets"
import "./FilterPresets.css"

export default function FilterPresets({
  active,
  onChange,
}: {
  active: string;
  onChange: (id: string) => void;
}) {
  return (
    <div className="filter-presets" role="group" aria-label="Filter presets">
      {presets.map((preset) => (
        <button
          key={preset.id}
          className={preset.id === active ? "chosen" : ""}
          aria-pressed={preset.id === active}
          onClick={() => onChange(preset.id === active ? "" : preset.id)}
        >
          {preset.label}
        </button>
      ))}
    </div>
  );
}