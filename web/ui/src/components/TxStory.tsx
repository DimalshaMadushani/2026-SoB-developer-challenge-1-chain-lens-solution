import React, { useState } from "react";
import { buildTxStory } from "../lib/story";

export default function TxStory({ tx }: { tx: any }) {
  const s = buildTxStory(tx);

  return (
    <div className="story-grid">
      <StoryBox title="What Happened" icon="⟳">
        {s.whatHappened}
      </StoryBox>
      <StoryBox title="Who Paid Whom" icon="→">
        {s.whoPaidWhom}
      </StoryBox>
      <div className="story-box story-box--full">
        <div className="story-box-title">◈ WHAT DID IT COST</div>
        <div className="story-box-content">
          <CostSection tx={tx} costText={s.cost} />
        </div>
      </div>
      <div className="story-box story-box--full">
        <RiskySection tx={tx} />
      </div>
    </div>
  );
}

function StoryBox({ title, icon, children }: { title: string; icon: string; children: React.ReactNode }) {
  return (
    <div className="story-box">
      <div className="story-box-title">{icon} {title}</div>
      <div className="story-box-content">{children}</div>
    </div>
  );
}

/* ── Cost + Size Section ───────────────────────────────────── */
function CostSection({ tx, costText }: { tx: any; costText: string }) {
  const vbytes: number    = tx?.vbytes ?? 0;
  const weight: number    = tx?.weight ?? 0;
  const sizeBytes: number = tx?.size_bytes ?? 0;
  const feeSats: number   = tx?.fee_sats ?? 0;
  const feeRate: number   = tx?.fee_rate_sat_vb ?? 0;
  const segwit: boolean   = !!tx?.segwit;

  const savings      = tx?.segwit_savings;
  const nonWitness   = savings?.non_witness_bytes ?? sizeBytes;
  const witnessBytes = savings?.witness_bytes ?? 0;
  const totalBytes   = savings?.total_bytes ?? sizeBytes;
  const barMax       = Math.max(totalBytes, 1);

  return (
    <div className="cost-layout">

      {/* ── Left: explanation + bar ── */}
      <div className="cost-left">
        <p className="risky-desc">{costText}</p>

        <div className="cost-explainer">
          <div className="cost-explainer-title">Why size affects your fee</div>
          <p className="cost-explainer-body">
            Miners rank transactions by <strong>fee rate</strong> — satoshis paid per virtual byte (sat/vB).
            A bigger transaction takes more block space, so you pay more total even at the same rate.
            {segwit && <> SegWit reduces the <em>billed</em> size by counting signature data at a discount.</>}
          </p>

          {segwit && totalBytes > 0 && (
            <div className="cost-bar-section">
              <div className="cost-bar-header">
                <span className="cost-bar-label">Data breakdown</span>
                <div className="cost-bar-legend">
                  <span className="cost-bar-dot cost-bar-dot--base" />Base
                  {witnessBytes > 0 && <><span className="cost-bar-dot cost-bar-dot--witness" />Witness</>}
                </div>
              </div>
              <div className="cost-bar-track">
                <div className="cost-bar-seg cost-bar-seg--base"
                  style={{ width: `${(nonWitness / barMax) * 100}%` }}
                  title={`Base: ${nonWitness}B`} />
                {witnessBytes > 0 && (
                  <div className="cost-bar-seg cost-bar-seg--witness"
                    style={{ width: `${(witnessBytes / barMax) * 100}%` }}
                    title={`Witness: ${witnessBytes}B`} />
                )}
              </div>
              <div className="cost-bar-footer">
                {nonWitness}B base + {witnessBytes}B witness = {totalBytes}B raw
                &nbsp;→&nbsp;billed as only <strong>{vbytes} vB</strong>
              </div>
            </div>
          )}
        </div>
      </div>

      {/* ── Right: stat grid ── */}
      <div className="cost-right">
        <div className="cost-stat-grid">
          <div className="cost-stat-card">
            <span className="cost-stat-card-label">Virtual size</span>
            <span className="cost-stat-card-value">{vbytes}<span className="cost-stat-card-unit">vB</span></span>
            <span className="cost-stat-card-hint">what you're billed on</span>
          </div>
          <div className="cost-stat-card">
            <span className="cost-stat-card-label">Weight</span>
            <span className="cost-stat-card-value">{weight}<span className="cost-stat-card-unit">WU</span></span>
            <span className="cost-stat-card-hint">vB = weight ÷ 4</span>
          </div>
          <div className="cost-stat-card">
            <span className="cost-stat-card-label">Raw size</span>
            <span className="cost-stat-card-value">{sizeBytes}<span className="cost-stat-card-unit">B</span></span>
            <span className="cost-stat-card-hint">full serialized tx</span>
          </div>
          <div className="cost-stat-card cost-stat-card--highlight">
            <span className="cost-stat-card-label">Fee rate</span>
            <span className="cost-stat-card-value">{feeRate}<span className="cost-stat-card-unit">sat/vB</span></span>
            <span className="cost-stat-card-hint">{feeSats.toLocaleString()} sats total</span>
          </div>
        </div>
      </div>

    </div>
  );
}

/* ── Risky Section ─────────────────────────────────────────── */
function RiskySection({ tx }: { tx: any }) {
  const [showRbfInputs, setShowRbfInputs]         = useState(false);
  const [showRelativeLocks, setShowRelativeLocks]  = useState(false);

  const rbf: boolean          = !!tx?.rbf_signaling;
  const locktime: number      = tx?.locktime ?? 0;
  const locktimeType: string  = tx?.locktime_type ?? "none";
  const locktimeValue: number = tx?.locktime_value ?? 0;
  const warnings: { code: string }[] = tx?.warnings || [];
  const vin: any[]            = tx?.vin || [];

  const hasAbsoluteLock  = locktimeType !== "none" && locktime > 0;
  const hasRelativeLocks = vin.some((i) => i?.relative_timelock?.enabled);
  const otherWarnings    = warnings.filter((w) => w.code !== "RBF_SIGNALING");

  return (
    <div>
      <div className="story-box-title">⚑ Anything Risky</div>

      <div className="risky-body">

        {/* ── RBF Row ── */}
        <div className="risky-row">
          <div className="risky-row-left">
            <div className="risky-row-label">
              Replace-By-Fee
              <span className="risky-row-sub">nSequence</span>
            </div>
            <div className={`risky-pill ${rbf ? "risky-pill--warn" : "risky-pill--ok"}`}>
              {rbf ? "Signaling" : "Not signaling"}
            </div>
          </div>

          <div className="risky-row-right">
            <p className="risky-desc">
              {rbf
                ? "The sender can broadcast a higher-fee replacement before this confirms. Recipients should wait for at least one confirmation before treating payment as final."
                : "This transaction is not marked replaceable via RBF."}
            </p>

            {rbf && (
              <div className="rbf-steps">
                <div className="rbf-step">
                  <span className="rbf-step-num">1</span>
                  <span>Original TX broadcast with low fee</span>
                </div>
                <div className="rbf-step-connector" />
                <div className="rbf-step">
                  <span className="rbf-step-num">2</span>
                  <span>Sits unconfirmed in the mempool</span>
                </div>
                <div className="rbf-step-connector" />
                <div className="rbf-step rbf-step--active">
                  <span className="rbf-step-num rbf-step-num--active">3</span>
                  <span>Can be replaced by higher-fee version</span>
                </div>
              </div>
            )}

            <button className="risky-toggle" onClick={() => setShowRbfInputs(v => !v)}>
              {showRbfInputs ? "▾" : "▸"} nSequence values
              <span className="risky-toggle-hint">&lt; 0xFFFFFFFE = signals RBF</span>
            </button>

            {showRbfInputs && (
              <div className="risky-table">
                <div className="risky-table-head">
                  <span>Input</span>
                  <span>nSequence (hex)</span>
                  <span>Status</span>
                </div>
                {vin.map((inp: any, idx: number) => {
                  const seq     = inp.sequence ?? 0xffffffff;
                  const signals = seq < 0xfffffffe;
                  return (
                    <div key={idx} className="risky-table-row">
                      <span className="risky-mono">vin #{idx}</span>
                      <span className="risky-mono">0x{seq.toString(16).toUpperCase().padStart(8, "0")}</span>
                      <span className={`risky-tag ${signals ? "risky-tag--warn" : "risky-tag--ok"}`}>
                        {signals ? "signals RBF" : "no RBF"}
                      </span>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </div>

        <div className="risky-divider" />

        {/* ── Absolute Timelock Row ── */}
        <div className="risky-row">
          <div className="risky-row-left">
            <div className="risky-row-label">
              Absolute Timelock
              <span className="risky-row-sub">nLocktime</span>
            </div>
            <div className={`risky-pill ${hasAbsoluteLock ? "risky-pill--warn" : "risky-pill--ok"}`}>
              {hasAbsoluteLock
                ? (locktimeType === "block" ? `Block #${locktimeValue.toLocaleString()}` : `Timestamp ${locktimeValue.toLocaleString()}`)
                : "None"}
            </div>
          </div>

          <div className="risky-row-right">
            <p className="risky-desc">
              Prevents this transaction from being mined until a specific block height or Unix timestamp is reached.
            </p>
            <div className="risky-kv-grid">
              <span className="risky-kv-key">Block height</span>
              <span className="risky-kv-val">locktime &lt; 500,000,000 — wait until block #N</span>
              <span className="risky-kv-key">Unix time</span>
              <span className="risky-kv-val">locktime ≥ 500,000,000 — wait until date/time</span>
              <span className="risky-kv-key">Current value</span>
              <span className={`risky-kv-val ${hasAbsoluteLock ? "risky-kv-val--warn" : "risky-kv-val--ok"}`}>
                {locktime} ({hasAbsoluteLock ? `active — ${locktimeType}` : "no lock"})
              </span>
            </div>
          </div>
        </div>

        <div className="risky-divider" />

        {/* ── Relative Timelock Row ── */}
        <div className="risky-row">
          <div className="risky-row-left">
            <div className="risky-row-label">
              Relative Timelock
              <span className="risky-row-sub">nSequence per input</span>
            </div>
            <div className={`risky-pill ${hasRelativeLocks ? "risky-pill--warn" : "risky-pill--ok"}`}>
              {hasRelativeLocks
                ? `${vin.filter(i => i?.relative_timelock?.enabled).length} input(s) locked`
                : "None"}
            </div>
          </div>

          <div className="risky-row-right">
            <p className="risky-desc">
              Counts from when the <em>output being spent</em> was confirmed. Delays spending by N blocks or seconds after that output was mined — regardless of the current block height.
            </p>

            <button className="risky-toggle" onClick={() => setShowRelativeLocks(v => !v)}>
              {showRelativeLocks ? "▾" : "▸"} Per-input relative timelock status
            </button>

            {showRelativeLocks && (
              <div className="risky-table">
                <div className="risky-table-head">
                  <span>Input</span>
                  <span>nSequence (hex)</span>
                  <span>Relative lock</span>
                </div>
                {vin.map((inp: any, idx: number) => {
                  const rtl     = inp?.relative_timelock;
                  const enabled = rtl?.enabled ?? false;
                  return (
                    <div key={idx} className="risky-table-row">
                      <span className="risky-mono">vin #{idx}</span>
                      <span className="risky-mono">0x{(inp.sequence ?? 0xffffffff).toString(16).toUpperCase().padStart(8, "0")}</span>
                      <span className={`risky-tag ${enabled ? "risky-tag--warn" : "risky-tag--ok"}`}>
                        {enabled ? `locked (${rtl?.type ?? "?"})` : "no lock"}
                      </span>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </div>

        {/* ── Other warnings ── */}
        {otherWarnings.length > 0 && (
          <>
            <div className="risky-divider" />
            <div className="risky-row">
              <div className="risky-row-left">
                <div className="risky-row-label">Warnings</div>
                <div className="risky-pill risky-pill--warn">{otherWarnings.length} warning{otherWarnings.length !== 1 ? "s" : ""}</div>
              </div>
              <div className="risky-row-right">
                <div className="risky-warn-tags">
                  {otherWarnings.map((w, i) => (
                    <span key={i} className="risky-tag risky-tag--warn">{w.code}</span>
                  ))}
                </div>
              </div>
            </div>
          </>
        )}

      </div>
    </div>
  );
}
