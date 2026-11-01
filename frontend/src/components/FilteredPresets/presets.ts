import type { ApiChange } from "../../api/types";

export type Preset = {
    id: string;
    label: string;
    matches: (change: ApiChange) => boolean;
};

function isToday(value: string){
    return new Date(value).toDateString() === new Date().toDateString();
}

export const presets: Preset[] = [
    {
        id: "action",
        label: "Action required",
        matches: (c) => c.status === "detected" || c.status === "reviewing",
    },
    {
        id: "high",
        label: "High risk only",
        matches: (c) => c.risk === "high" || c.risk === "critical",
    },
    {
        id: "today",
        label: "Unreviewed today",
        matches: (c) => c.status === "detected" && isToday(c.createdAt),
    },
    {
        id: "explained",
        label: "Explained drift",
        matches: (c) => c.status === "explained",
    },
];