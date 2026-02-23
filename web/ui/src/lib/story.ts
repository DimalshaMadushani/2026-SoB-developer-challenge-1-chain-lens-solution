type Warning = { code: string };
type Tx = any;

function isCoinbase(tx: Tx) {
  const vin = tx?.vin;
  if (!Array.isArray(vin) || vin.length !== 1) return false;
  return vin[0]?.script_type === "coinbase";
}

function labelScript(t: string) {
  const m: Record<string, string> = {
    p2pkh: "Standard Bitcoin address (legacy)",
    p2sh: "Script-based address (P2SH)",
    p2wpkh: "Modern SegWit address",
    p2wsh: "Advanced SegWit script",
    p2tr: "Taproot address (new format)",
    op_return: "Data-only output (OP_RETURN)",
    unknown: "Unrecognized script type",
  };
  return m[t] || t;
}

export function buildTxStory(tx: Tx) {
  const coinbase = isCoinbase(tx);

  const inN = tx?.vin?.length ?? 0;
  const outN = tx?.vout?.length ?? 0;

  const fee = tx?.fee_sats ?? 0;
  const feerate = tx?.fee_rate_sat_vb ?? 0;

  const segwit = !!tx?.segwit;
  const rbf = !!tx?.rbf_signaling;

  const warnings: Warning[] = tx?.warnings || [];
  const warningCodes = warnings.map(w => w.code);

  // Group outputs by address to explain "who received most"
  const outputs = (tx?.vout || [])
    .filter((o: any) => o.script_type !== "op_return" && (o.value_sats ?? 0) > 0);

  const byAddr = new Map<string, number>();
  for (const o of outputs) {
    const a = o.address || "(no visible address)";
    byAddr.set(a, (byAddr.get(a) || 0) + (o.value_sats || 0));
  }

  const top = [...byAddr.entries()]
    .sort((a, b) => b[1] - a[1])
    .slice(0, 3);


  const whatHappened = coinbase
    ? "This is the special coinbase transaction that appears at the beginning of every block. It creates new bitcoin as a mining reward and collects the fees paid by other transactions in the block."
    : `This transaction takes funds from ${inN} earlier output${inN === 1 ? "" : "s"} and distributes them into ${outN} new output${outN === 1 ? "" : "s"}.`;

  const whoPaidWhom = coinbase
    ? (top.length === 0
        ? "The newly created bitcoin does not show standard recipient addresses."
        : `The mining reward is sent to: ${top.map(([a]) => a).join(", ")}.`)
    : (top.length === 0
        ? "There are no regular payment outputs in this transaction."
        : `Most of the value in this transaction is sent to: ${top.map(([a]) => a).join(", ")}.`);

  const cost = coinbase
    ? "This transaction does not pay a fee. Instead, it receives the fees paid by other transactions in the block."
    : `The sender paid ${fee.toLocaleString()} satoshis as a network fee to miners (${feerate} sat/vB). Higher fee rates usually help transactions confirm faster.`;

  const risky: string[] = [];

  if (!coinbase && rbf) {
    risky.push(
      "This transaction signals Replace-By-Fee (RBF), meaning it could be replaced with a higher-fee version before confirmation."
    );
  }

  if (warningCodes.includes("DUST_OUTPUT")) {
    risky.push(
      "One or more outputs are very small ('dust'), which may cost more to spend than they are worth."
    );
  }

  if (warningCodes.includes("UNKNOWN_OUTPUT_SCRIPT")) {
    risky.push(
      "Some outputs use an uncommon or unknown script type. Not all wallets may recognize them."
    );
  }

  if (warningCodes.includes("HIGH_FEE")) {
    risky.push(
      "The transaction fee appears unusually high compared to typical transactions."
    );
  }

  if (!coinbase && !segwit) {
    risky.push(
      "This transaction does not use SegWit. SegWit transactions are typically more space-efficient and may cost less."
    );
  }

  if (risky.length === 0) {
    risky.push("No obvious issues detected in this transaction.");
  }

  return {
    whatHappened,
    whoPaidWhom,
    cost,
    risky,
    outputTypeSummary: (tx?.vout || []).reduce((acc: any, o: any) => {
      const k = labelScript(o.script_type || "unknown");
      acc[k] = (acc[k] || 0) + 1;
      return acc;
    }, {})
  };
}