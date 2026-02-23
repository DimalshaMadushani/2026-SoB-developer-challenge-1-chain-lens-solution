import React, { useMemo, useState } from "react";
import TxStory from "./components/TxStory";
import ValueFlow from "./components/ValueFlow";
import SegwitSavings from "./components/SegwitSavings";
import TechDetails from "./components/TechDetails";
import { sats, shortHash } from "./lib/format";
import OutputScriptTypes from "./components/OutputScriptTypes";
import InputScriptTypes from "./components/InputScriptTypes";
import TxIdExplainer from "./components/TxIdExplainer";
import "./styles.css";

async function postJSON(url: string, body: any) {
  const r = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const text = await r.text();
  let j: any = null;
  try { j = text ? JSON.parse(text) : null; } catch {
    throw new Error(`Server returned non-JSON (HTTP ${r.status})`);
  }
  if (!r.ok || j?.ok === false) throw new Error(j?.error?.message || "Request failed");
  return j;
}

export function Info({ text }: { text: string }) {
  return (
    <span className="info-wrap">
      <span className="info-trigger">i</span>
      <span className="info-tooltip">{text}</span>
    </span>
  );
}

export default function App() {
  const [fixture, setFixture] = useState("");
  const [txResult, setTxResult] = useState<any>(null);
  const [blockResult, setBlockResult] = useState<any>(null);
  const [selectedBlockTx, setSelectedBlockTx] = useState<any>(null);
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);

  async function analyzeTx() {
    setErr("");
    setTxResult(null);
    setBusy(true);
    try {
      const out = await postJSON("/api/analyze/tx", { fixture_json: fixture });
      console.log("TX analyze output:", out);
      setTxResult(out);
    } catch (e: any) {
      setErr(e.message || "Failed");
    } finally {
      setBusy(false);
    }
  }

  async function analyzeBlock(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setErr("");
    setBlockResult(null);
    setSelectedBlockTx(null);
    setBusy(true);
    try {
      const fd = new FormData(e.currentTarget);
      const r = await fetch("/api/analyze/block", { method: "POST", body: fd });
      const text = await r.text();
      let j: any = null;
      try { j = text ? JSON.parse(text) : null; } catch {
        throw new Error(`Server returned non-JSON (HTTP ${r.status})`);
      }
      if (!r.ok || j?.ok === false) throw new Error(j?.error?.message || "Block analyze failed");
      setBlockResult(j.block);
    } catch (e: any) {
      setErr(e.message || "Block analyze failed");
    } finally {
      setBusy(false);
    }
  }

  const txOk = txResult?.ok;
  const blockOk = blockResult?.ok;

  const blockTxs = useMemo(() => {
    const arr = blockResult?.transactions || [];
    return Array.isArray(arr) ? arr : [];
  }, [blockResult]);

  return (
    <div className="app-wrapper">
      {/* Header */}
      <header className="app-header">
        <div className="app-header-icon">₿</div>
        <div>
          <div className="app-title">Chain Lens</div>
          <div className="app-subtitle">Bitcoin Transaction & Block Visualizer</div>
        </div>
      </header>

      {/* Error */}
      {err && (
        <div className="error-banner">
          <span>⚠</span>
          <span>{err}</span>
        </div>
      )}

      {/* ── Transaction Mode ── */}
      <section>
        <div className="section-header">
          <div className="section-badge">TX</div>
          <h2 className="section-title">Transaction Mode</h2>
        </div>
        <p className="section-desc">
          Paste a fixture JSON to decode and visualize a raw Bitcoin transaction.
        </p>

        <textarea
          className="json-textarea"
          value={fixture}
          onChange={(e) => setFixture(e.target.value)}
          rows={10}
          placeholder='{"network":"mainnet","raw_tx":"...","prevouts":[...]}'
        />

        <div style={{ marginTop: 12 }}>
          <button className="btn-primary" onClick={analyzeTx} disabled={busy}>
            {busy ? <><span className="spinner" /> Analyzing…</> : "→ Analyze Transaction"}
          </button>
        </div>

        {txOk && (
          <div className="result-stack" style={{ marginTop: 20 }}>
            {/* Summary Bar */}
            <div className="tx-summary-bar">
              <div className="tx-summary-item">
                <div className="tx-summary-label">
                  TXID <Info text="Unique identifier of this transaction on the Bitcoin network." />
                </div>
                <div className="tx-summary-value" style={{ fontSize: 11 }}>{txResult.txid}</div>
              </div>
              <div className="tx-summary-item">
                <div className="tx-summary-label">
                  Fee <Info text="The difference between total inputs and outputs, paid to miners." />
                </div>
                <div className="tx-summary-value large">{sats(txResult.fee_sats)}</div>
              </div>
              <div className="tx-summary-item">
                <div className="tx-summary-label">
                  Fee Rate <Info text="Fee paid per virtual byte. Higher rates usually confirm faster." />
                </div>
                <div className="tx-summary-value large">{txResult.fee_rate_sat_vb} <span style={{ fontSize: 11, fontWeight: 400 }}>sat/vB</span></div>
              </div>
              <div className="tx-summary-item">
                <div className="tx-summary-label">
                  Inputs / Outputs <Info text="Where the money comes from vs. where it goes." />
                </div>
                <div className="tx-summary-value large">
                  {txResult.vin?.length ?? 0} <span style={{ color: "var(--text-muted)", fontWeight: 400 }}>/</span> {txResult.vout?.length ?? 0}
                </div>
              </div>
            </div>

            <TxStory tx={txResult} />

            <div className="grid-flow">
              <ValueFlow tx={txResult} />
              <SegwitSavings tx={txResult} />
            </div>

            <TxIdExplainer tx={txResult} />

            <InputScriptTypes tx={txResult} />
            <OutputScriptTypes tx={txResult} />
            <TechDetails title="transaction.json" data={txResult} />
          </div>
        )}
      </section>

      <hr className="section-divider" />

      {/* ── Block Mode ── */}
      <section>
        <div className="section-header">
          <div className="section-badge">BLK</div>
          <h2 className="section-title">Block Mode</h2>
        </div>
        <p className="section-desc">
          Upload blk, rev, and xor files. The backend returns a capped list of transactions.
        </p>

        <form onSubmit={analyzeBlock}>
          <div className="file-input-group">
            <label className="file-input-label">
              BLK file
              <input name="blk_file" type="file" required />
            </label>
            <label className="file-input-label">
              REV file
              <input name="rev_file" type="file" required />
            </label>
            <label className="file-input-label">
              XOR file
              <input name="xor_file" type="file" required />
            </label>
            <div style={{ marginTop: 4 }}>
              <button type="submit" className="btn-primary" disabled={busy}>
                {busy ? <><span className="spinner" /> Analyzing…</> : "→ Analyze Block Files"}
              </button>
            </div>
          </div>
        </form>

        {blockOk && (
          <div className="result-stack" style={{ marginTop: 20 }}>
            {/* Block Overview */}
            <div className="card">
              <div className="card-title">Block Overview</div>
              <div className="block-stats-grid">
                <div className="block-stat-item" style={{ gridColumn: "1 / -1" }}>
                  <div className="block-stat-label">Block Hash</div>
                  <div className="block-stat-value" style={{ fontSize: 11 }}>
                    {blockResult.block_header?.block_hash}
                  </div>
                </div>
                <div className="block-stat-item">
                  <div className="block-stat-label">Transactions</div>
                  <div className="block-stat-value">{blockResult.tx_count}</div>
                </div>
                <div className="block-stat-item">
                  <div className="block-stat-label">Total Fees</div>
                  <div className="block-stat-value">{sats(blockResult.block_stats?.total_fees_sats ?? 0)}</div>
                </div>
                <div className="block-stat-item">
                  <div className="block-stat-label">Avg Fee Rate</div>
                  <div className="block-stat-value">{blockResult.block_stats?.avg_fee_rate_sat_vb} <span style={{ fontSize: 10, fontWeight: 400 }}>sat/vB</span></div>
                </div>
              </div>
            </div>

            {/* Transaction list */}
            <div className="card">
              <div className="card-title">
                Transactions
                <span style={{ fontSize: 11, fontWeight: 400, color: "var(--text-muted)", marginLeft: 6 }}>
                  showing first {blockTxs.length}
                </span>
              </div>
              <p className="section-desc" style={{ marginBottom: 0 }}>
                Click a transaction to view its full breakdown below.
              </p>

              <div className="tx-list">
                {blockTxs.map((t: any, idx: number) => (
                  <button
                    key={idx}
                    type="button"
                    className={`tx-list-item${selectedBlockTx?.txid === t.txid ? " selected" : ""}`}
                    onClick={() => setSelectedBlockTx(t)}
                  >
                    <div className="tx-list-hash">{shortHash(t.txid, 14, 10)}</div>
                    <div className="tx-list-meta">
                      <span>{sats(t.fee_sats ?? 0)}</span>
                      <span>{t.fee_rate_sat_vb ?? 0} sat/vB</span>
                    </div>
                  </button>
                ))}
              </div>
            </div>

            {selectedBlockTx && (
              <div className="result-stack">
                <div className="card">
                  <div className="card-title">Selected Transaction</div>
                  <div style={{ fontFamily: "var(--font-mono)", fontSize: 12, color: "var(--text-secondary)", wordBreak: "break-all" }}>
                    {selectedBlockTx.txid}
                  </div>
                </div>

                <TxStory tx={selectedBlockTx} />

                <div className="grid-flow">
                  <ValueFlow tx={selectedBlockTx} />
                  <SegwitSavings tx={selectedBlockTx} />
                </div>

                <TxIdExplainer tx={selectedBlockTx} />

                <InputScriptTypes tx={selectedBlockTx} />
                <OutputScriptTypes tx={selectedBlockTx} />
                <TechDetails title="selected_transaction.json" data={selectedBlockTx} />
              </div>
            )}
          </div>
        )}
      </section>
    </div>
  );
}