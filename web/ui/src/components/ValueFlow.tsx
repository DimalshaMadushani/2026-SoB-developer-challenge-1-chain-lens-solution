import React from "react";
import { sats, shortHash } from "../lib/format";

type Props = { tx: any };

export default function ValueFlow({ tx }: Props) {
  const vin = tx?.vin || [];
  const vout = tx?.vout || [];

  const isCoinbase =
    vin?.length === 1 &&
    (vin[0]?.script_type === "coinbase" ||
      (vin[0]?.txid === "0000000000000000000000000000000000000000000000000000000000000000" &&
        vin[0]?.vout === 4294967295));

  const inputs = vin.map((i: any, idx: number) => ({
    id: `in-${idx}`,
    label: i.address ? shortHash(i.address, 10, 6) : `Input ${idx + 1}`,
    value: i?.prevout?.value_sats ?? 0,
  }));

  const outputs = vout
    .filter((o: any) => (o.value_sats ?? 0) > 0 && o.script_type !== "op_return")
    .map((o: any) => ({
      id: `out-${o.n}`,
      label: o.address ? shortHash(o.address, 10, 6) : `Output ${o.n}`,
      value: o.value_sats ?? 0,
      type: o.script_type || "unknown",
    }));

  const hasOpReturn = vout.some((o: any) => o.script_type === "op_return");

  const totalIn = tx?.total_input_sats ?? inputs.reduce((s: number, x: any) => s + x.value, 0);
  const totalOut = tx?.total_output_sats ?? outputs.reduce((s: number, x: any) => s + x.value, 0);
  const fee = Math.max(0, totalIn - totalOut);

  const W = 900;
  const pad = 18;
  const colW = 290;
  const rowH = 54;
  const inX = pad;
  const outX = W - pad - colW;
  const topY = 20;

  const inY = (i: number) => topY + 90 + i * rowH;
  const outY = (i: number) => topY + 90 + i * rowH;

  const maxRows = Math.max(inputs.length, outputs.length, 1);
  const H = topY + 90 + maxRows * rowH + 10;
  const midX1 = inX + colW;
  const midX2 = outX;

  return (
    <div className="value-flow-card">
      <div className="card-title">Value Flow</div>

      <svg
        width="100%"
        viewBox={`0 0 ${W} ${H}`}
        preserveAspectRatio="xMidYMin meet"
        style={{ display: "block", maxWidth: "100%", height: "auto" }}
      >
        <text x={inX} y={topY + 18} fontSize="14" fontWeight="700" fill="var(--text-muted)" fontFamily="var(--font-display)">INPUTS</text>
        <text x={outX + colW} y={topY + 18} fontSize="14" fontWeight="700" fill="var(--text-muted)" textAnchor="end" fontFamily="var(--font-display)">OUTPUTS</text>

        <rect x={W / 2 - 160} y={topY + 6} width={320} height={42} rx={10} fill="#fff4e6" stroke="#ffd591" />
        <text x={W / 2} y={topY + 32} textAnchor="middle" fontSize="13" fontWeight="700" fill="#c45c00" fontFamily="var(--font-display)">
          {isCoinbase ? "Block Reward + Fees" : `Fee: ${sats(fee)}`}
        </text>

        {inputs.map((it: any, idx: number) => (
          <g key={it.id}>
            <rect x={inX} y={inY(idx)} width={colW} height={44} rx={10} fill="#f9f9f6" stroke="#e8e5dc" />
            <text x={inX + 12} y={inY(idx) + 17} fontSize="11" fill="#9e9385" fontFamily="var(--font-mono)">{it.label}</text>
            <text x={inX + 12} y={inY(idx) + 34} fontSize="12" fontWeight="700" fill="#1a1610" fontFamily="var(--font-mono)">{sats(it.value)}</text>
          </g>
        ))}

        {outputs.map((ot: any, idx: number) => (
          <g key={ot.id}>
            <rect x={outX} y={outY(idx)} width={colW} height={44} rx={10} fill="#f0fdf4" stroke="#a7f3d0" />
            <text x={outX + 12} y={outY(idx) + 17} fontSize="11" fill="#9e9385" fontFamily="var(--font-mono)">{ot.label}</text>
            <text x={outX + 12} y={outY(idx) + 34} fontSize="12" fontWeight="700" fill="#1a1610" fontFamily="var(--font-mono)">{sats(ot.value)}</text>
          </g>
        ))}

        {inputs.map((it: any, i: number) =>
          outputs.slice(0, Math.min(outputs.length, 6)).map((ot: any, j: number) => {
            const y1 = inY(i) + 22;
            const y2 = outY(j) + 22;
            const mx = (midX1 + midX2) / 2;
            const d = `M ${midX1} ${y1} C ${mx} ${y1}, ${mx} ${y2}, ${midX2} ${y2}`;
            return <path key={`${it.id}-${ot.id}`} d={d} fill="none" stroke="#f7931a" strokeWidth="1.2" opacity="0.25" />;
          })
        )}
      </svg>

      <div className="value-flow-simple-text">
        <strong>In simple terms: </strong>
        {isCoinbase ? (
          <>
            This is the <strong>coinbase transaction</strong> — the first in every block. It creates new bitcoin
            as a block reward and collects fees. The green boxes are where the miner receives the payout.
          </>
        ) : (
          <>
            Imagine you had <strong>{sats(totalIn)}</strong>.
            {outputs.length > 0 ? (
              <> You send {outputs.map((o: any, idx: number) => (
                <span key={o.id}>
                  <strong>{sats(o.value)}</strong>
                  {idx < outputs.length - 1 ? ", " : ""}
                </span>
              ))} to {outputs.length === 1 ? "one recipient" : "different recipients"}.</>
            ) : (
              <> This transaction has no standard payment outputs.</>
            )}{" "}
            The remaining <strong>{sats(fee)}</strong> goes to miners as a processing fee.
          </>
        )}
      </div>

      {hasOpReturn && (
        <div className="value-flow-tip">
          <div className="value-flow-tip-icon">i</div>
          <div>
            <strong>OP_RETURN outputs</strong> don't send money to anyone — they store a small piece of
            data on the blockchain, like a short digital note attached to the transaction. They're excluded
            from the value flow above since they don't represent a transfer of funds, but can reveal the
            transaction's purpose.
          </div>
        </div>
      )}
    </div>
  );
}
