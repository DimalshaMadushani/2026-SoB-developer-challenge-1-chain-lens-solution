export function sats(n: number) {
  return n.toLocaleString("en-US") + " sats";
}

export function btcFromSats(n: number) {
  return (n / 100_000_000).toFixed(8) + " BTC";
}

export function shortHash(h: string, left = 10, right = 8) {
  if (!h) return "";
  if (h.length <= left + right + 3) return h;
  return `${h.slice(0, left)}...${h.slice(h.length - right)}`;
}

export function pct(n: number) {
  return `${n.toFixed(2)}%`;
}