/** A TCP port that a process listens on in the container. */
export interface PortInfo {
  port: number;
  addr: string;
  process?: string;
}

/** A port of the container on 127.0.0.1 of the host (ADR-023). */
export interface Forward {
  port: number;
  host_port: number;
  url: string;
  created: string;
}

/** The state of topic ports/ID. */
export interface PortsState {
  listening: PortInfo[];
  forwards: Forward[];
  known: boolean;
}

/** One row of the Ports view: a port that listens, has a forward, or both. */
export interface PortRow {
  port: number;
  process: string;
  addr: string;
  listening: boolean;
  forward: Forward | null;
}

/** Returns one row for each port that listens or has a forward, by port. */
export function portRows(st: PortsState): PortRow[] {
  const rows = new Map<number, PortRow>();
  for (const l of st.listening) {
    rows.set(l.port, {
      port: l.port,
      process: l.process ?? "",
      addr: l.addr,
      listening: true,
      forward: null,
    });
  }
  for (const f of st.forwards) {
    const r = rows.get(f.port);
    if (r) {
      r.forward = f;
    } else {
      rows.set(f.port, { port: f.port, process: "", addr: "", listening: false, forward: f });
    }
  }
  return [...rows.values()].sort((a, b) => a.port - b.port);
}

/**
 * Returns the URL that opens a forward on the forward origin of the
 * gateway. The origin shows one forward at a time: the path selects it.
 */
export function gatewayForwardURL(
  hostname: string,
  forwardPort: number,
  repo: string,
  port: number,
): string {
  const host = hostname.includes(":") && !hostname.startsWith("[") ? `[${hostname}]` : hostname;
  return `https://${host}:${forwardPort}/_jad/open/${encodeURIComponent(repo)}/${port}`;
}

/** Reports whether text is a port number from 1 to 65535. */
export function validPort(text: string): boolean {
  if (!/^[0-9]{1,5}$/.test(text)) {
    return false;
  }
  const n = Number(text);
  return n >= 1 && n <= 65535;
}
