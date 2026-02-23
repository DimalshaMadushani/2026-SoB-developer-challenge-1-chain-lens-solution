import React from "react";
import { sats, shortHash } from "../lib/format";

type Tx = any;

type ScriptInfo = {
  title: string;
  short: string;
  detail: string;
};

function scriptInfo(scriptType: string): ScriptInfo {
  const t = (scriptType || "unknown").toLowerCase();
  const map: Record<string, ScriptInfo> = {
    p2pkh: {
      title: "P2PKH — Legacy",
      short: "Classic Bitcoin address. Works everywhere.",
      detail: "The original Bitcoin address format. Safe and universally supported, but often uses more block space than newer types.",
    },
    p2sh: {
      title: "P2SH — Script Hash",
      short: "A wrapper for special spending conditions.",
      detail: "Used for multisig or complex scripts. The actual rules are only revealed when the coin is spent.",
    },
    p2wpkh: {
      title: "P2WPKH — Native SegWit",
      short: "Modern address type. Usually lower fees.",
      detail: "SegWit puts signature data in a discounted area, so transactions cost less for the same activity.",
    },
    p2wsh: {
      title: "P2WSH — SegWit Script",
      short: "SegWit for more complex scripts.",
      detail: "Used for advanced conditions (like multisig) while benefiting from SegWit's space discount.",
    },
    p2tr: {
      title: "P2TR — Taproot",
      short: "Newest format. More efficient and private.",
      detail: "Taproot can make complex spending conditions look simple on-chain, often reducing fees and improving privacy.",
    },
    op_return: {
      title: "OP_RETURN — Data",
      short: "Not a payment. Stores a small note on-chain.",
      detail: "Intentionally unspendable. Used to embed a short piece of data (like a tag or proof) into the blockchain.",
    },
    coinbase: {
      title: "Coinbase",
      short: "Block reward creation output.",
      detail: "Creates new coins as a block reward and collects fees from other transactions in the block.",
    },
    unknown: {
      title: "Unknown Type",
      short: "Script type not recognized by this tool.",
      detail: "May still be valid Bitcoin script. Some wallets may not support it.",
    },
  };
  return map[t] || map["unknown"];
}

function normalizeType(t: string) {
  return (t || "unknown").toLowerCase();
}

export default function OutputScriptTypes({ tx }: { tx: Tx }) {
  const vout = tx?.vout || [];
  if (!Array.isArray(vout) || vout.length === 0) return null;

  const byType = new Map<string, any[]>();
  for (const o of vout) {
    const k = normalizeType(o?.script_type);
    byType.set(k, [...(byType.get(k) || []), o]);
  }

  const order = ["p2wpkh", "p2tr", "p2wsh", "p2sh", "p2pkh", "op_return", "unknown"];
  const types = [...byType.keys()].sort((a, b) => {
    const ia = order.indexOf(a);
    const ib = order.indexOf(b);
    return (ia === -1 ? 999 : ia) - (ib === -1 ? 999 : ib);
  });

  return (
    <div className="scripts-wrapper">
      <div className="scripts-section-title">Outputs — Script Type Labels</div>
      <div className="scripts-section-desc">
        Each output is "locked" with a script rule. The label shows what kind of address or condition is used.
      </div>

      <div style={{ display: "grid", gap: 10 }}>
        {types.map((t) => {
          const info = scriptInfo(t);
          const outs = byType.get(t) || [];

          return (
            <div key={t} className="script-type-group">
              <div className="script-type-header">
                <div className="script-type-name">{info.title}</div>
                <div className="script-type-count">{outs.length} output{outs.length !== 1 ? "s" : ""}</div>
              </div>

              <div className="script-type-short">{info.short}</div>
              <div className="script-type-detail">{info.detail}</div>

              <div className="script-io-list">
                {outs.map((o: any, idx: number) => (
                  <div key={idx} className="script-io-item">
                    <span className="script-io-sats">{sats(o?.value_sats ?? 0)}</span>
                    <span className="script-io-index">vout #{o?.n}</span>
                    <div className="script-io-addr">
                      {o?.address
                        ? o.address
                        : t === "op_return"
                          ? "No address — data output, not a payment"
                          : "No address shown"}
                    </div>
                    {t === "op_return" && o?.op_return_data_hex && (
                      <div className="script-io-addr" style={{ color: "var(--text-muted)" }}>
                        Data (hex): {shortHash(o.op_return_data_hex, 18, 10)}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
