import { describe, expect, it } from "vitest";
import { gatewayForwardURL, portRows, validPort } from "./ports";

describe("portRows", () => {
  it("joins the listening ports and the forwards", () => {
    const f = { port: 18080, host_port: 18080, url: "http://127.0.0.1:18080/", created: "" };
    const g = { port: 9000, host_port: 41000, url: "http://127.0.0.1:41000/", created: "" };
    const rows = portRows({
      known: true,
      listening: [
        { port: 18080, addr: "127.0.0.1", process: "node" },
        { port: 5432, addr: "::" },
      ],
      forwards: [f, g],
    });
    expect(rows.map((r) => [r.port, r.listening, r.forward?.host_port ?? null])).toEqual([
      [5432, true, null],
      [9000, false, 41000],
      [18080, true, 18080],
    ]);
    expect(rows[2]?.process).toBe("node");
  });
});

describe("gatewayForwardURL", () => {
  it("names the repo and the port", () => {
    expect(gatewayForwardURL("host.example", 7435, "ab12", 5173)).toBe(
      "https://host.example:7435/_jad/open/ab12/5173",
    );
  });
  it("puts an IPv6 address in brackets", () => {
    expect(gatewayForwardURL("2001:db8::1", 7435, "a", 80)).toBe(
      "https://[2001:db8::1]:7435/_jad/open/a/80",
    );
  });
});

describe("validPort", () => {
  it("takes 1 to 65535", () => {
    expect(["1", "18080", "65535"].every(validPort)).toBe(true);
    expect(["0", "65536", "", "80a", "-1", "1.5"].some(validPort)).toBe(false);
  });
});
