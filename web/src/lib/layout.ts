/** The layout of one repo: the panel sizes and what is collapsed. */
export interface Layout {
  /** The share of the work area for the agent panel, 0.2 to 0.8. */
  side: number;
  /** The width of the file explorer in px. */
  explorer: number;
  explorerOpen: boolean;
  /** The pane that fills the work area, if any. */
  max: "" | "editor" | "agents";
}

export const presets = {
  balanced: { side: 0.42, max: "" },
  agents: { side: 0.68, max: "" },
  editor: { side: 0.28, max: "" },
} as const;
export type Preset = keyof typeof presets;

export const defaultLayout: Layout = {
  side: presets.balanced.side,
  explorer: 240,
  explorerOpen: true,
  max: "",
};

/** Returns a value inside lo and hi, or fallback if the value is not a finite number. */
export function clamp(v: unknown, lo: number, hi: number, fallback: number): number {
  return typeof v === "number" && Number.isFinite(v) ? Math.min(Math.max(v, lo), hi) : fallback;
}

/** Reads a layout from text that the page stored. Bad or missing fields get the default. */
export function parseLayout(text: string | null): Layout {
  let raw: Partial<Record<keyof Layout, unknown>> = {};
  try {
    const v: unknown = JSON.parse(text ?? "{}");
    if (v && typeof v === "object") {
      raw = v as typeof raw;
    }
  } catch {
    // A broken value gives the default layout.
  }
  return {
    side: clamp(raw.side, 0.2, 0.8, defaultLayout.side),
    explorer: Math.round(clamp(raw.explorer, 160, 520, defaultLayout.explorer)),
    explorerOpen: typeof raw.explorerOpen === "boolean" ? raw.explorerOpen : true,
    max: raw.max === "editor" || raw.max === "agents" ? raw.max : "",
  };
}

/** Returns the preset that the layout matches, or "" for a custom size. */
export function presetOf(l: Layout): Preset | "" {
  for (const [name, p] of Object.entries(presets) as [Preset, (typeof presets)[Preset]][]) {
    if (Math.abs(l.side - p.side) < 0.005 && l.max === "") {
      return name;
    }
  }
  return "";
}
