import React from "react";
import { sats, shortHash } from "../lib/format";

type Tx = any;

type ScriptInfo = {
  title: string;
  short: string;
  detail: string;
};

function normalizeType(t: string) {
  return (t || "unknown").toLowerCase();
}

function inputScriptInfo(scriptType: string): ScriptInfo {
  const t = normalizeType(scriptType);
  const map: Record<string, ScriptInfo> = {
    p2pkh: {
      title: "P2PKH — Legacy script",
      short: "Unlocked with a standard signature (older style).",
      detail: "A classic legacy output script. Widely supported, but often uses more block space than newer formats.",
    },
    "p2sh-p2wpkh": {
      title: "P2SH-P2WPKH — Wrapped SegWit",
      short: "SegWit wrapped inside a legacy-compatible address.",
      detail: "A compatibility format: behaves like SegWit internally, but looks like a P2SH address externally.",
    },
    "p2sh-p2wsh": {
      title: "P2SH-P2WSH — Wrapped SegWit Script",
      short: "Complex SegWit script inside a legacy wrapper.",
      detail: "Often used for multisig or advanced scripts while staying compatible with older wallets.",
    },
    p2wpkh: {
      title: "P2WPKH — Native SegWit",
      short: "Modern SegWit script. Typically cheaper fees.",
      detail: "Signature data is placed in a discounted area, making this format more fee-efficient.",
    },
    p2wsh: {
      title: "P2WSH — Native SegWit Script",
      short: "SegWit script for complex scripts like multisig.",
      detail: "Used when the spent output had a script (not just a single key). Still benefits from the SegWit discount.",
    },
    p2tr_keypath: {
      title: "Taproot Key-Path script",
      short: "Taproot script via the simplest (single-key) path.",
      detail: "Uses a single Schnorr signature. Efficient and privacy-preserving.",
    },
    p2tr_scriptpath: {
      title: "Taproot Script-Path script",
      short: "Taproot script using a specific script condition.",
      detail: "Reveals a specific spending branch in the Taproot tree. Still generally efficient.",
    },
    unknown: {
      title: "Unknown Type",
      short: "This script type wasn't recognized.",
      detail: "It may still be valid Bitcoin script, but it's not classified in this tool.",
    },
  };
  return map[t] || map["unknown"];
}

export default function InputScriptTypes({ tx }: { tx: Tx }) {
  const vin = tx?.vin || [];
  if (!Array.isArray(vin) || vin.length === 0) return null;

  const byType = new Map<string, any[]>();
  for (const i of vin) {
    const k = normalizeType(i?.script_type);
    byType.set(k, [...(byType.get(k) || []), i]);
  }

  const order = ["p2wpkh", "p2wsh", "p2sh-p2wpkh", "p2sh-p2wsh", "p2tr_keypath", "p2tr_scriptpath", "p2pkh", "unknown"];
  const types = [...byType.keys()].sort((a, b) => {
    const ia = order.indexOf(a);
    const ib = order.indexOf(b);
    return (ia === -1 ? 999 : ia) - (ib === -1 ? 999 : ib);
  });

  return (
    <div className="scripts-wrapper">
      <div className="scripts-section-title">Inputs — Script Type Labels</div>
      <div className="scripts-section-desc">
        Inputs are where the transaction gets its money from. The label shows how each input was "unlocked" to be spent.
      </div>

      <div style={{ display: "grid", gap: 10 }}>
        {types.map((t) => {
          const info = inputScriptInfo(t);
          const ins = byType.get(t) || [];

          return (
            <div key={t} className="script-type-group">
              <div className="script-type-header">
                <div className="script-type-name">{info.title}</div>
                <div className="script-type-count">{ins.length} input{ins.length !== 1 ? "s" : ""}</div>
              </div>

              <div className="script-type-short">{info.short}</div>
              <div className="script-type-detail">{info.detail}</div>

              <div className="script-io-list">
                {ins.map((i: any, idx: number) => {
                  const prevVal = i?.prevout?.value_sats ?? 0;
                  const ref = i?.address
                    ? i.address
                    : i?.txid && i?.vout !== undefined
                      ? `${shortHash(i.txid, 12, 8)}:${i.vout}`
                      : `Input ${idx + 1}`;

                  return (
                    <div key={idx} className="script-io-item">
                      <span className="script-io-sats">{sats(prevVal)}</span>
                      <span className="script-io-index">vin #{idx}</span>
                      <div className="script-io-addr">From: {ref}</div>
                    </div>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
