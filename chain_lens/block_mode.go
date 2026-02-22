package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
)

// Bitcoin Core "CVarInt" 

func readCoreVarInt(c *Cursor) (uint64, error) {
	var n uint64 = 0
	for {
		ch, err := c.u8()
		if err != nil {
			return 0, err
		}
		n = (n << 7) | uint64(ch&0x7F)
		if (ch & 0x80) != 0 {
			n += 1
			continue
		}
		return n, nil
	}
}

// XOR decode

func xorDecode(data, key []byte) []byte {
	if len(key) == 0 {
		return data
	}
	allZero := true
	for _, b := range key {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return data
	}
	out := make([]byte, len(data))
	for i := range data {
		out[i] = data[i] ^ key[i%len(key)]
	}
	return out
}

// Core record framing: [magic(4)][size(4 LE)][payload]
// (blk is aligned, rev might be misaligned, so we resync for rev)

func parseCoreRecordsAligned(fileBytes []byte) [][]byte {
	cur := NewCursor(fileBytes)
	var recs [][]byte
	for cur.remaining() > 0 {
		if cur.remaining() < 8 {
			break
		}
		_, _ = cur.take(4) // magic
		sz, err := cur.u32le()
		if err != nil {
			break
		}
		if cur.remaining() < int(sz) {
			break
		}
		p, err := cur.take(int(sz))
		if err != nil {
			break
		}
		recs = append(recs, p)
	}
	return recs
}

func parseCoreRecordsResync(fileBytes []byte, magic []byte) [][]byte {
	data := fileBytes
	n := len(data)
	i := 0
	out := [][]byte{}

	for {
		if i+8 > n {
			break
		}
		if i+4 <= n && (len(magic) == 4) && (string(data[i:i+4]) != string(magic)) {
			// find next magic
			j := indexOf(data, magic, i+1)
			if j == -1 {
				break
			}
			i = j
			if i+8 > n {
				break
			}
		}
		sz := int(uint32(data[i+4]) | uint32(data[i+5])<<8 | uint32(data[i+6])<<16 | uint32(data[i+7])<<24)
		start := i + 8
		end := start + sz
		if end > n {
			break
		}
		out = append(out, data[start:end])
		i = end
	}
	return out
}

func indexOf(hay []byte, needle []byte, from int) int {
	for i := from; i+len(needle) <= len(hay); i++ {
		match := true
		for j := range needle {
			if hay[i+j] != needle[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// Merkle
func merkleRootFromTxids(txidLEs [][]byte) []byte {
	if len(txidLEs) == 0 {
		z := make([]byte, 32)
		return z
	}
	layer := make([][]byte, len(txidLEs))
	for i := range txidLEs {
		tmp := make([]byte, 32)
		copy(tmp, txidLEs[i])
		layer[i] = tmp
	}
	for len(layer) > 1 {
		if len(layer)%2 == 1 {
			layer = append(layer, layer[len(layer)-1])
		}
		next := [][]byte{}
		for i := 0; i < len(layer); i += 2 {
			h := hash256(append(layer[i], layer[i+1]...))
			next = append(next, h)
		}
		layer = next
	}
	return layer[0]
}


// Block header
type BlockHeader struct {
	Version        uint32
	PrevBlockHash  string
	MerkleRoot     string
	MerkleRootLE   []byte
	Timestamp      uint32
	BitsHex        string
	Nonce          uint32
	BlockHash      string
	HeaderBytes    []byte
}

func parseBlockHeader(cur *Cursor) (*BlockHeader, error) {
	start := cur.I
	ver, err := cur.u32le()
	if err != nil {
		return nil, err
	}
	prevLE, err := cur.take(32)
	if err != nil {
		return nil, err
	}
	mrLE, err := cur.take(32)
	if err != nil {
		return nil, err
	}
	ts, err := cur.u32le()
	if err != nil {
		return nil, err
	}
	bits, err := cur.take(4)
	if err != nil {
		return nil, err
	}
	nonce, err := cur.u32le()
	if err != nil {
		return nil, err
	}
	hdrBytes := cur.B[start:cur.I]
	if len(hdrBytes) != 80 {
		return nil, errors.New("Block header must be 80 bytes")
	}
	bhLE := hash256(hdrBytes)
	return &BlockHeader{
		Version:       ver,
		PrevBlockHash: revHex(prevLE),
		MerkleRoot:    revHex(mrLE),
		MerkleRootLE:  mrLE,
		Timestamp:     ts,
		BitsHex:       hex.EncodeToString(bits),
		Nonce:         nonce,
		BlockHash:     revHex(bhLE),
		HeaderBytes:   hdrBytes,
	}, nil
}


// Streaming TX slicing from block payload

func parseTxFromBlockStream(blockCur *Cursor) (*ParsedTx, error) {
	start := blockCur.I

	// version
	if _, err := blockCur.u32le(); err != nil {
		return nil, err
	}

	segwit := false
	if blockCur.remaining() >= 2 && blockCur.B[blockCur.I] == 0x00 && blockCur.B[blockCur.I+1] == 0x01 {
		segwit = true
		if _, err := blockCur.take(2); err != nil {
			return nil, err
		}
	}

	vinCnt, _, err := readVarInt(blockCur)
	if err != nil {
		return nil, err
	}
	for i := 0; i < int(vinCnt); i++ {
		if _, err := blockCur.take(32); err != nil { return nil, err }
		if _, err := blockCur.take(4); err != nil { return nil, err }
		slen, _, err := readVarInt(blockCur)
		if err != nil { return nil, err }
		if _, err := blockCur.take(int(slen)); err != nil { return nil, err }
		if _, err := blockCur.take(4); err != nil { return nil, err }
	}

	voutCnt, _, err := readVarInt(blockCur)
	if err != nil { return nil, err }
	for i := 0; i < int(voutCnt); i++ {
		if _, err := blockCur.take(8); err != nil { return nil, err }
		plen, _, err := readVarInt(blockCur)
		if err != nil { return nil, err }
		if _, err := blockCur.take(int(plen)); err != nil { return nil, err }
	}

	if segwit {
		for i := 0; i < int(vinCnt); i++ {
			itemCnt, _, err := readVarInt(blockCur)
			if err != nil { return nil, err }
			for k := 0; k < int(itemCnt); k++ {
				ln, _, err := readVarInt(blockCur)
				if err != nil { return nil, err }
				if _, err := blockCur.take(int(ln)); err != nil { return nil, err }
			}
		}
	}

	if _, err := blockCur.take(4); err != nil { // locktime
		return nil, err
	}

	raw := blockCur.B[start:blockCur.I]
	return parseTx(raw)
}

// Undo decompression

func decompressAmount(x uint64) uint64 {
	if x == 0 {
		return 0
	}
	x -= 1
	e := x % 10
	x /= 10
	var n uint64
	if e < 9 {
		d := (x % 9) + 1
		x /= 9
		n = x*10 + d
	} else {
		n = x + 1
	}
	for e > 0 {
		n *= 10
		e--
	}
	return n
}

var secpP *bigIntWrap = mustBigFromHex("FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFEFFFFFC2F")

type bigIntWrap struct{ v *big.Int }

func mustBigFromHex(h string) *bigIntWrap {
	n := new(big.Int)
	n.SetString(h, 16)
	return &bigIntWrap{v: n}
}

func modSqrtSecp256k1(a *big.Int) *big.Int {
	if a.Sign() == 0 {
		return big.NewInt(0)
	}
	// y = a^((p+1)/4) mod p
	exp := new(big.Int).Add(secpP.v, big.NewInt(1))
	exp.Div(exp, big.NewInt(4))
	y := new(big.Int).Exp(a, exp, secpP.v)
	// verify
	yy := new(big.Int).Mul(y, y)
	yy.Mod(yy, secpP.v)
	aa := new(big.Int).Mod(new(big.Int).Set(a), secpP.v)
	if yy.Cmp(aa) != 0 {
		return nil
	}
	return y
}

func decompressScript(cur *Cursor) ([]byte, error) {
	nSize, err := readCoreVarInt(cur)
	if err != nil {
		return nil, err
	}

	switch nSize {
	case 0:
		h160, err := cur.take(20)
		if err != nil { return nil, err }
		return append(append([]byte{0x76, 0xa9, 0x14}, h160...), 0x88, 0xac), nil
	case 1:
		h160, err := cur.take(20)
		if err != nil { return nil, err }
		return append(append([]byte{0xa9, 0x14}, h160...), 0x87), nil
	case 2, 3:
		x, err := cur.take(32)
		if err != nil { return nil, err }
		pubkey := append([]byte{byte(nSize)}, x...)
		return append(append([]byte{0x21}, pubkey...), 0xac), nil
	case 4, 5:
		xBytes, err := cur.take(32)
		if err != nil { return nil, err }
		x := new(big.Int).SetBytes(xBytes)
		// y^2 = x^3 + 7 mod p
		x3 := new(big.Int).Exp(x, big.NewInt(3), secpP.v)
		y2 := new(big.Int).Add(x3, big.NewInt(7))
		y2.Mod(y2, secpP.v)
		y := modSqrtSecp256k1(y2)
		var pub []byte
		if y == nil {
			pub = append([]byte{0x04}, xBytes...)
			pub = append(pub, make([]byte, 32)...)
		} else {
			wantOdd := (nSize == 5)
			if (y.Bit(0) == 1) != wantOdd {
				y.Sub(secpP.v, y)
			}
			yBytes := y.FillBytes(make([]byte, 32))
			pub = append([]byte{0x04}, xBytes...)
			pub = append(pub, yBytes...)
		}
		return append(append([]byte{0x41}, pub...), 0xac), nil
	default:
		if nSize < 6 {
			return nil, fmt.Errorf("Invalid CScriptCompressor n_size=%d", nSize)
		}
		rawLen := int(nSize - 6)
		if rawLen > cur.remaining() {
			return nil, fmt.Errorf("CScriptCompressor raw_len too big: n_size=%d, raw_len=%d, remaining=%d", nSize, rawLen, cur.remaining())
		}
		return cur.take(rawLen)
	}
}

func parseCoinFromUndo(cur *Cursor) (map[string]any, error) {
	_, err := readCoreVarInt(cur) // code
	if err != nil {
		return nil, err
	}
	_, err = readCoreVarInt(cur) // Bitcoin Core format includes an extra varint here (alignment/metadata)
	if err != nil {
		return nil, err
	}
	compValue, err := readCoreVarInt(cur)
	if err != nil {
		return nil, err
	}
	valueSats := decompressAmount(compValue)
	spk, err := decompressScript(cur)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"value_sats":        int64(valueSats),
		"script_pubkey":     spk,
		"script_pubkey_hex": hex.EncodeToString(spk),
	}, nil
}

func parseBlockUndo(undoPayload []byte, txs []*ParsedTx) ([][]map[string]any, error) {
	if len(txs) == 0 {
		return [][]map[string]any{}, nil
	}

	cur := NewCursor(undoPayload)
	expected := len(txs) - 1

	txUndoCnt, _, err := readVarInt(cur)
	if err != nil {
		return nil, err
	}
	if int(txUndoCnt) != expected {
		return nil, fmt.Errorf("Undo txundo count mismatch: got %d, expected %d", txUndoCnt, expected)
	}

	allPrev := [][]map[string]any{}
	for txIndex := 1; txIndex < len(txs); txIndex++ {
		vinLen := len(txs[txIndex].Vin)
		inUndoCnt, _, err := readVarInt(cur)
		if err != nil {
			return nil, err
		}
		if int(inUndoCnt) != vinLen {
			return nil, fmt.Errorf("Undo input count mismatch for tx index %d: got %d, expected %d", txIndex, inUndoCnt, vinLen)
		}
		prevs := []map[string]any{}
		for j := 0; j < int(inUndoCnt); j++ {
			coin, err := parseCoinFromUndo(cur)
			if err != nil {
				next40 := ""
				if cur.remaining() > 0 {
					end := cur.I + 40
					if end > len(cur.B) {
						end = len(cur.B)
					}
					next40 = hex.EncodeToString(cur.B[cur.I:end])
				}
				return nil, fmt.Errorf("Undo coin parse failed: tx_index=%d, input_index=%d, undo_offset=%d, remaining=%d, next40=%s, err=%v",
					txIndex, j, cur.I, cur.remaining(), next40, err,
				)
			}
			prevs = append(prevs, coin)
		}
		allPrev = append(allPrev, prevs)
	}

	if cur.remaining() != 0 {
		return nil, errors.New("Trailing bytes after undo payload")
	}
	return allPrev, nil
}

// Coinbase BIP34 height
func decodeBIP34Height(scriptSig []byte) *int {
	if len(scriptSig) == 0 {
		return nil
	}
	i := 0
	op := scriptSig[i]
	i++

	readN := func(n int) []byte {
		if i+n > len(scriptSig) {
			return nil
		}
		out := scriptSig[i : i+n]
		i += n
		return out
	}

	if op >= 0x01 && op <= 0x4b {
		ln := int(op)
		data := readN(ln)
		if data == nil {
			return nil
		}
		v := int(leBytesToU64(data))
		return &v
	}
	if op == 0x4c {
		if i >= len(scriptSig) { return nil }
		ln := int(scriptSig[i]); i++
		data := readN(ln)
		if data == nil { return nil }
		v := int(leBytesToU64(data))
		return &v
	}
	if op == 0x4d {
		if i+2 > len(scriptSig) { return nil }
		ln := int(scriptSig[i]) | int(scriptSig[i+1])<<8
		i += 2
		data := readN(ln)
		if data == nil { return nil }
		v := int(leBytesToU64(data))
		return &v
	}
	if op == 0x4e {
		if i+4 > len(scriptSig) { return nil }
		ln := int(scriptSig[i]) | int(scriptSig[i+1])<<8 | int(scriptSig[i+2])<<16 | int(scriptSig[i+3])<<24
		i += 4
		data := readN(ln)
		if data == nil { return nil }
		v := int(leBytesToU64(data))
		return &v
	}
	return nil
}

func leBytesToU64(b []byte) uint64 {
	var out uint64
	for i := 0; i < len(b) && i < 8; i++ {
		out |= uint64(b[i]) << (8 * i)
	}
	return out
}


// Matching blk <-> rev

func parseBlockForMatching(blockPayload []byte) (*BlockHeader, []*ParsedTx, error) {
	bcur := NewCursor(blockPayload)
	hdr, err := parseBlockHeader(bcur)
	if err != nil { return nil, nil, err }

	txCount, _, err := readVarInt(bcur)
	if err != nil { return nil, nil, err }

	txs := make([]*ParsedTx, 0, txCount)
	txidLEs := make([][]byte, 0, txCount)

	for i := 0; i < int(txCount); i++ {
		tx, err := parseTxFromBlockStream(bcur)
		if err != nil { return nil, nil, err }
		txs = append(txs, tx)
		// txid hex -> LE bytes
		txidBE, _ := hex.DecodeString(tx.Txid)
		txidLE := make([]byte, 32)
		for k := 0; k < 32; k++ {
			txidLE[k] = txidBE[31-k]
		}
		txidLEs = append(txidLEs, txidLE)
	}

	if bcur.remaining() != 0 {
		return nil, nil, errors.New("Trailing bytes after block transactions")
	}

	computed := merkleRootFromTxids(txidLEs)
	if string(computed) != string(hdr.MerkleRootLE) {
		return nil, nil, errors.New("Merkle mismatch")
	}

	if len(txs) == 0 {
		return nil, nil, errors.New("Block has zero transactions")
	}
	return hdr, txs, nil
}

func quickUndoTxUndoCount(undoPayload []byte) (int, error) {
	cur := NewCursor(undoPayload)
	v, _, err := readVarInt(cur)
	if err != nil {
		return 0, err
	}
	return int(v), nil
}

func findMatchingUndoIndex(txs []*ParsedTx, revPayloads [][]byte, unused map[int]bool) (int, error) {
	expected := len(txs) - 1
	candidates := []int{}

	for j := range unused {
		v, err := quickUndoTxUndoCount(revPayloads[j])
		if err == nil && v == expected {
			candidates = append(candidates, j)
		}
	}

	for _, j := range candidates {
		if _, err := parseBlockUndo(revPayloads[j], txs); err == nil {
			return j, nil
		}
	}

	// fallback try all remaining
	for j := range unused {
		if _, err := parseBlockUndo(revPayloads[j], txs); err == nil {
			return j, nil
		}
	}
	return -1, errors.New("No matching undo record found for this block")
}


// Build per-tx report (same shape as tx-mode, with coinbase/undo)

func buildTxReportFromParsed(tx *ParsedTx, prevoutsForTx []map[string]any, isCoinbase bool) (map[string]any, error) {
	vinOut := []map[string]any{}
	voutOut := []map[string]any{}

	var totalIn int64 = 0
	var totalOut int64 = 0

	for idx, inp := range tx.Vin {
		var prev map[string]any
		if !isCoinbase {
			if prevoutsForTx == nil || idx >= len(prevoutsForTx) {
				return nil, errors.New("Missing undo prevout for a non-coinbase input")
			}
			prev = prevoutsForTx[idx]
			totalIn += prev["value_sats"].(int64)
		}

		inType := "coinbase"
		var inAddr any = nil
		var wscriptAsm *string = nil
		if !isCoinbase && prev != nil {
			inType2, addr2, ws2 := classifyInputSpend(prev["script_pubkey"].([]byte), inp.ScriptSig, inp.Witness)
			inType = inType2
			inAddr = addr2
			wscriptAsm = ws2
		}

		entry := map[string]any{
			"txid":           inp.Txid,
			"vout":           int(inp.Vout),
			"sequence":       int(inp.Sequence),
			"script_sig_hex": hex.EncodeToString(inp.ScriptSig),
			"script_asm":     disassembleScript(inp.ScriptSig),
			"witness":        func() []string { if tx.SegWit { return inp.Witness }; return []string{} }(),
			"script_type":    inType,
			"address":        inAddr,
			"relative_timelock": relativeTimelock(inp.Sequence),
		}
		if prev != nil {
			entry["prevout"] = map[string]any{
				"value_sats":        prev["value_sats"].(int64),
				"script_pubkey_hex": prev["script_pubkey_hex"].(string),
			}
		}
		if wscriptAsm != nil && (inType == "p2wsh" || inType == "p2sh-p2wsh") {
			entry["witness_script_asm"] = *wscriptAsm
		}
		vinOut = append(vinOut, entry)
	}

	unknownOut := false
	dust := false

	for _, outp := range tx.Vout {
		stype, addr, extra := classifySPK(outp.ScriptPubKey)
		totalOut += int64(outp.ValueSats)

		if stype == "unknown" { unknownOut = true }
		if stype != "op_return" && outp.ValueSats < 546 { dust = true }

		entry := map[string]any{
			"n":                outp.N,
			"value_sats":       int64(outp.ValueSats),
			"script_pubkey_hex": hex.EncodeToString(outp.ScriptPubKey),
			"script_asm":        disassembleScript(outp.ScriptPubKey),
			"script_type":       stype,
			"address":           addr,
		}
		for k, v := range extra { entry[k] = v }
		voutOut = append(voutOut, entry)
	}

	var fee int64 = 0
	if !isCoinbase {
		fee = totalIn - totalOut
		if fee < 0 {
			return nil, errors.New("Invalid accounting: total_output_sats exceeds total_input_sats")
		}
	}
	feeRate := 0.0
	if !isCoinbase && tx.VBytes > 0 {
		feeRate = float64(fee) / float64(tx.VBytes)
	}
	rbf := false
	if !isCoinbase {
		rbf = isRBF(tx.Vin)
	}
	ltType, ltVal := locktimeTypeValue(tx.Locktime)
	segwitSavings := computeSegwitSavings(tx.SegWit, tx.WitnessBytes, tx.NonWitnessBytesSavings, tx.SizeBytes)

	warnings := []map[string]any{}
	if !isCoinbase && (fee > 1_000_000 || feeRate > 200) {
		warnings = append(warnings, map[string]any{"code": "HIGH_FEE"})
	}
	if dust { warnings = append(warnings, map[string]any{"code": "DUST_OUTPUT"}) }
	if unknownOut { warnings = append(warnings, map[string]any{"code": "UNKNOWN_OUTPUT_SCRIPT"}) }
	if rbf { warnings = append(warnings, map[string]any{"code": "RBF_SIGNALING"}) }

	return map[string]any{
		"ok":                  true,
		"network":             "mainnet",
		"segwit":              tx.SegWit,
		"txid":                tx.Txid,
		"wtxid":               func() any { if tx.SegWit && tx.WTXID != nil { return *tx.WTXID }; return nil }(),
		"version":             int(tx.Version),
		"locktime":            int(tx.Locktime),
		"size_bytes":          tx.SizeBytes,
		"weight":              tx.Weight,
		"vbytes":              tx.VBytes,
		"total_input_sats":    totalIn,
		"total_output_sats":   totalOut,
		"fee_sats":            fee,
		"fee_rate_sat_vb":     round2(feeRate),
		"rbf_signaling":       rbf,
		"locktime_type":       ltType,
		"locktime_value":      ltVal,
		"segwit_savings":      segwitSavings,
		"vin":                 vinOut,
		"vout":                voutOut,
		"warnings":            warnings,
	}, nil
}

func analyzeOneBlock(blockPayload []byte, undoPayload []byte) ([]byte, error) {
	bcur := NewCursor(blockPayload)

	hdr, err := parseBlockHeader(bcur)
	if err != nil { return nil, err }

	txCount, _, err := readVarInt(bcur)
	if err != nil { return nil, err }

	txs := make([]*ParsedTx, 0, txCount)
	txidLEs := make([][]byte, 0, txCount)
	for i := 0; i < int(txCount); i++ {
		tx, err := parseTxFromBlockStream(bcur)
		if err != nil { return nil, err }
		txs = append(txs, tx)
		txidBE, _ := hex.DecodeString(tx.Txid)
		txidLE := make([]byte, 32)
		for k := 0; k < 32; k++ { txidLE[k] = txidBE[31-k] }
		txidLEs = append(txidLEs, txidLE)
	}
	if bcur.remaining() != 0 {
		return nil, errors.New("Trailing bytes after block transactions")
	}
	computed := merkleRootFromTxids(txidLEs)
	if string(computed) != string(hdr.MerkleRootLE) {
		return jsonError("MERKLE_MISMATCH",
			fmt.Sprintf("Computed merkle root %s does not match header %s", revHex(computed), hdr.MerkleRoot),
		), nil
	}
	if len(txs) == 0 {
		return nil, errors.New("Block has zero transactions")
	}

	prevoutsByTx, err := parseBlockUndo(undoPayload, txs)
	if err != nil { return nil, err }

	// coinbase checks
	cb := txs[0]
	if len(cb.Vin) != 1 {
		return nil, errors.New("Coinbase must have exactly one input")
	}
	cbIn := cb.Vin[0]
	if cbIn.Txid != stringsRepeat("00", 32) || int(cbIn.Vout) != 0xFFFFFFFF {
		return nil, errors.New("First transaction is not a valid coinbase (bad outpoint)")
	}
	cbHeight := decodeBIP34Height(cbIn.ScriptSig)
	var cbTotalOut int64
	for _, o := range cb.Vout {
		cbTotalOut += int64(o.ValueSats)
	}

	txReports := []map[string]any{}
	var totalFees int64 = 0
	var totalWeight int64 = 0
	var totalVbytesNonCB int64 = 0
	scriptSummary := map[string]int{}

	for i, tx := range txs {
		isCB := (i == 0)
		var prevs []map[string]any
		if !isCB {
			prevs = prevoutsByTx[i-1]
		}
		rep, err := buildTxReportFromParsed(tx, prevs, isCB)
		if err != nil { return nil, err }
		txReports = append(txReports, rep)
		totalWeight += int64(tx.Weight)

		for _, outpAny := range rep["vout"].([]map[string]any) {
			st, _ := outpAny["script_type"].(string)
			if st == "" { st = "unknown" }
			scriptSummary[st] = scriptSummary[st] + 1
		}

		if !isCB {
			totalFees += rep["fee_sats"].(int64)
			totalVbytesNonCB += int64(rep["vbytes"].(int))
		}
	}

	avgFeeRate := 0.0
	if totalVbytesNonCB > 0 {
		avgFeeRate = float64(totalFees) / float64(totalVbytesNonCB)
	}

	out := map[string]any{
		"ok":   true,
		"mode": "block",
		"block_header": map[string]any{
			"version":           int(hdr.Version),
			"prev_block_hash":   hdr.PrevBlockHash,
			"merkle_root":       hdr.MerkleRoot,
			"merkle_root_valid": true,
			"timestamp":         int(hdr.Timestamp),
			"bits":              hdr.BitsHex,
			"nonce":             int(hdr.Nonce),
			"block_hash":        hdr.BlockHash,
		},
		"tx_count": int(txCount),
		"coinbase": map[string]any{
			"bip34_height": func() any { if cbHeight == nil { return nil }; return *cbHeight }(),
			"coinbase_script_hex": hex.EncodeToString(cbIn.ScriptSig),
			"total_output_sats":   cbTotalOut,
		},
		"transactions": txReports,
		"block_stats": map[string]any{
			"total_fees_sats":      totalFees,
			"total_weight":         totalWeight,
			"avg_fee_rate_sat_vb":  round2(avgFeeRate),
			"script_type_summary":  scriptSummary,
		},
	}

	b, _ := json.Marshal(out)
	return b, nil
}

func stringsRepeat(s string, n int) string {
	if n <= 0 { return "" }
	out := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		out = append(out, s...)
	}
	return string(out)
}

// Entry

func runBlockMode(blkPath, revPath, xorPath string) ([]byte, int) {
	if err := mustFile(blkPath); err != nil { return jsonError("FILE_NOT_FOUND", err.Error()), 1 }
	if err := mustFile(revPath); err != nil { return jsonError("FILE_NOT_FOUND", err.Error()), 1 }
	if err := mustFile(xorPath); err != nil { return jsonError("FILE_NOT_FOUND", err.Error()), 1 }

	key, err := readAll(xorPath)
	if err != nil { return jsonError("IO_ERROR", err.Error()), 1 }

	blkRaw, err := readAll(blkPath)
	if err != nil { return jsonError("IO_ERROR", err.Error()), 1 }
	revRaw, err := readAll(revPath)
	if err != nil { return jsonError("IO_ERROR", err.Error()), 1 }

	if len(blkRaw) < 4 {
		return jsonError("INVALID_BLOCK_FILES", "blk file too small"), 1
	}
	magic := blkRaw[:4]

	blkRecords := parseCoreRecordsAligned(blkRaw)
	revRecords := parseCoreRecordsResync(revRaw, magic)
	if len(blkRecords) == 0 || len(revRecords) == 0 {
		return jsonError("MISSING_RECORDS", "No block/undo records found"), 1
	}

	blkPayloads := make([][]byte, 0, len(blkRecords))
	for _, r := range blkRecords { blkPayloads = append(blkPayloads, xorDecode(r, key)) }

	revPayloads := make([][]byte, 0, len(revRecords))
	for _, r := range revRecords { revPayloads = append(revPayloads, xorDecode(r, key)) }

	unused := map[int]bool{}
	for i := range revPayloads { unused[i] = true }

	for i, blockPayload := range blkPayloads {
		_, txs, err := parseBlockForMatching(blockPayload)
		if err != nil {
			return jsonError("INVALID_BLOCK", fmt.Sprintf("Block parse failed at blk_index=%d: %v", i, err)), 1
		}

		j, err := findMatchingUndoIndex(txs, revPayloads, unused)
		if err != nil {
			return jsonError("INVALID_BLOCK", fmt.Sprintf("Undo match failed for blk_index=%d: %v", i, err)), 1
		}
		delete(unused, j)

		reportBytes, err := analyzeOneBlock(blockPayload, revPayloads[j])
		if err != nil {
			return jsonError("INVALID_BLOCK", fmt.Sprintf("Block analysis failed at blk_index=%d, rev_index=%d: %v", i, j, err)), 1
		}

		// if analyzeOneBlock returns structured error JSON (merkle mismatch), forward it
		var check map[string]any
		_ = json.Unmarshal(reportBytes, &check)
		if okVal, _ := check["ok"].(bool); !okVal {
			return reportBytes, 1
		}

		blockHash := check["block_header"].(map[string]any)["block_hash"].(string)
		outPath := "out/" + blockHash + ".json"
		_ = os.WriteFile(outPath, reportBytes, 0o644)

		if i == 0 {
			break
		}
	}

	return []byte(`{"ok":true}`), 0
}