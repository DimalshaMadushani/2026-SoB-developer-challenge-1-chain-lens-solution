import React, { useState } from "react";
import { pct } from "../lib/format";

function InfoTip({ text }: { text: string }) {
  const [open, setOpen] = useState(false);
  return (
    <span className="info-wrap" style={{ marginLeft: 6 }}>
      <button
        type="button"
        className="info-trigger"
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        aria-label="More info"
      >
        i
      </button>
      {open && (
        <span className="info-tooltip" style={{ visibility: "visible", opacity: 1 }}>
          {text}
        </span>
      )}
    </span>
  );
}

export default function SegwitSavings({ tx }: { tx: any }) {
  const s = tx?.segwit_savings;

  const tooltipText =
    "SegWit moves signature data into a discounted area of the block. " +
    "The same payment takes up less paid block space, which often reduces fees.";

  const hasSavings = !!s && (s.weight_actual != null || s.weight_if_legacy != null);

  const Bar = ({ label, value, max, highlight }: { label: string; value: number; max: number; highlight?: boolean }) => (
    <div className="segwit-bar-wrap">
      <div className="segwit-bar-label-row">
        <span>{label}</span>
        <span>{value}</span>
      </div>
      <div className="segwit-bar-track">
        <div
          className={`segwit-bar-fill${highlight ? "" : " legacy"}`}
          style={{ width: `${(value / Math.max(max, 1)) * 100}%` }}
        />
      </div>
    </div>
  );

  if (!hasSavings) {
    return (
      <div className="segwit-card">
        <div className="card-title">
          SegWit Discount <InfoTip text={tooltipText} />
        </div>
        <div className="segwit-no-savings">
          <strong>No SegWit discount.</strong>
          <div style={{ marginTop: 6, fontSize: 12, color: "var(--text-muted)", lineHeight: 1.5 }}>
            This transaction uses an older legacy format, meaning it takes up more paid block space
            than a comparable SegWit transaction would. It's still valid Bitcoin — just no space savings here.
          </div>
        </div>
      </div>
    );
  }

  const actual = s.weight_actual ?? 0;
  const legacy = s.weight_if_legacy ?? 0;
  const max = Math.max(actual, legacy, 1);
  const savingsPct = s.savings_pct ?? 0;

  const friendlyLine = savingsPct > 0
    ? `About ${pct(savingsPct)} less paid block space thanks to SegWit.`
    : "SegWit is used, but minimal space savings in this case.";

  return (
    <div className="segwit-card">
      <div className="card-title">
        SegWit Discount <InfoTip text={tooltipText} />
      </div>

      <div style={{ fontSize: 12, color: "var(--text-muted)", marginBottom: 12, lineHeight: 1.5 }}>
        Comparing actual block space used vs. what it would cost without SegWit.
      </div>

      <Bar label="Actual weight" value={actual} max={max} highlight />
      <Bar label="If legacy format" value={legacy} max={max} />

      <div className="segwit-savings-badge">
        ↓ {pct(savingsPct)} saved
      </div>

      <div style={{ marginTop: 12, fontSize: 12, color: "var(--text-secondary)", lineHeight: 1.5 }}>
        <strong>{friendlyLine}</strong> Less block space usually means lower transaction fees.
      </div>
    </div>
  );
}
