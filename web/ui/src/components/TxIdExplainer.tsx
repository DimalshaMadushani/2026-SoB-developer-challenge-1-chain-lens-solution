import React, { useState } from "react";
import { Info } from "../App";

interface Props {
  tx: any;
}

export default function TxIdExplainer({ tx }: Props) {
  const [expanded, setExpanded] = useState(false);

  // Only render for SegWit transactions that have a wtxid
  if (!tx?.segwit || !tx?.wtxid) return null;

  const txid: string = tx.txid ?? "";
  const wtxid: string = tx.wtxid ?? "";

  // Check if txid === wtxid (coinbase / non-witness path)
  const same = txid === wtxid;

  return (
    <div className="txid-explainer">
      {/* Header row */}
      <div className="txid-explainer-header">
        <div className="txid-explainer-title">
          TXID vs wTXID
          <Info text="SegWit split the transaction ID into two: TXID (no witness) and wTXID (with witness). This fixed the transaction malleability bug." />
        </div>
        <button
          className="txid-toggle"
          onClick={() => setExpanded((x) => !x)}
          aria-expanded={expanded}
        >
          {expanded ? "▲ collapse" : "▼ what's the difference?"}
        </button>
      </div>

      {/* Explainer prose — collapsible */}
      {expanded && (
        <p className="txid-explainer-body">
          Before SegWit, a third party could tweak a signature (without breaking
          it) and produce a different TXID for the same payment—this was called{" "}
          <em>transaction malleability</em>. SegWit fixed it by removing witness
          data from the TXID hash. The <strong>TXID</strong> now only covers
          the transaction structure; the <strong>wTXID</strong> covers everything,
          including all witness stacks.
        </p>
      )}

      {/* Two hash cards */}
      <div className="txid-cards">
        {/* TXID */}
        <div className="txid-card txid-card--primary">
          <div className="txid-card-header">
            <span className="txid-card-badge txid-card-badge--primary">TXID</span>
            <span className="txid-card-subtitle">excludes witness data</span>
          </div>
          <div className="txid-card-hash">{txid}</div>
          <div className="txid-card-pills">
            <span className="txid-pill txid-pill--orange">Used for references</span>
            <span className="txid-pill txid-pill--orange">Block explorers</span>
          </div>
        </div>

        {/* wTXID */}
        <div className="txid-card txid-card--secondary">
          <div className="txid-card-header">
            <span className="txid-card-badge txid-card-badge--secondary">wTXID</span>
            <span className="txid-card-subtitle">includes witness data</span>
          </div>
          <div className="txid-card-hash">{wtxid}</div>
          <div className="txid-card-pills">
            <span className="txid-pill txid-pill--green">Used in witness merkle</span>
            <span className="txid-pill txid-pill--green">P2P relay</span>
          </div>
        </div>
      </div>

      {/* Same / different note */}
      {same ? (
        <div className="txid-note txid-note--same">
          <span>ℹ</span>
          <span>TXID and wTXID are identical — this is a coinbase or non-witness transaction.</span>
        </div>
      ) : (
        <div className="txid-note txid-note--diff">
          <span className="txid-note-dot" />
          <span>
            TXID and wTXID are <strong>different</strong> — this confirms witness
            data is present and SegWit malleability protection is active.
          </span>
        </div>
      )}
    </div>
  );
}
