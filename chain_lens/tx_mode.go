package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

type FixturePrevout struct {
	Txid            string `json:"txid"`
	Vout            int    `json:"vout"`
	ValueSats       int64  `json:"value_sats"`
	ScriptPubKeyHex string `json:"script_pubkey_hex"`
}

type TxFixture struct {
	Network string          `json:"network"`
	RawTx   string          `json:"raw_tx"`
	Prevouts []FixturePrevout `json:"prevouts"`
}

type ParsedInput struct {
	PrevTxidLE []byte
	Txid       string
	Vout       uint32
	ScriptSig  []byte
	Sequence   uint32
	Witness    []string
}

type ParsedOutput struct {
	N        int
	ValueSats uint64
	ScriptPubKey []byte
}

type ParsedTx struct {
	Version   uint32
	SegWit    bool
	Txid      string
	WTXID     *string
	Locktime  uint32

	Vin       []ParsedInput
	Vout      []ParsedOutput

	SizeBytes  int
	Weight     int
	VBytes     int
	WitnessBytes int
	NonWitnessBytesSavings int

	Raw      []byte
	Stripped []byte
	MarkerFlag []byte
}

func runTxMode(fixturePath string) ([]byte, int) {
	txt, err := readText(fixturePath)
	if err != nil {
		return jsonError("INVALID_FIXTURE", fmt.Sprintf("Cannot read fixture JSON: %v", err)), 1
	}

	var fx TxFixture
	if err := json.Unmarshal([]byte(txt), &fx); err != nil {
		return jsonError("INVALID_FIXTURE", fmt.Sprintf("Cannot read fixture JSON: %v", err)), 1
	}

	if fx.Network == "" || fx.RawTx == "" {
		return jsonError("INVALID_FIXTURE", "Fixture must include: network, raw_tx, prevouts"), 1
	}
	if fx.Network != "mainnet" {
		return jsonError("UNSUPPORTED_NETWORK", "Only mainnet is supported in Week 1 evaluation"), 1
	}

	raw, err := hexToBytesStrict(fx.RawTx)
	if err != nil {
		return jsonError("INVALID_HEX", fmt.Sprintf("raw_tx is not valid hex: %v", err)), 1
	}

	tx, err := parseTx(raw)
	if err != nil {
		return jsonError("INVALID_TX", err.Error()), 1
	}

	// build prevout map
	type key struct {
		Txid string
		Vout int
	}
	prevMap := map[key]map[string]any{}
	for _, p := range fx.Prevouts {
		if p.Txid == "" || p.ScriptPubKeyHex == "" {
			return jsonError("INVALID_FIXTURE", "Each prevout needs txid, vout, value_sats, script_pubkey_hex"), 1
		}
		k := key{Txid: p.Txid, Vout: p.Vout}
		if _, ok := prevMap[k]; ok {
			return jsonError("INCONSISTENT_PREVOUTS", fmt.Sprintf("Duplicated prevout entry for %s:%d", p.Txid, p.Vout)), 1
		}
		spk, err := hex.DecodeString(p.ScriptPubKeyHex)
		if err != nil {
			return jsonError("INVALID_FIXTURE", "prevout.script_pubkey_hex is not valid hex"), 1
		}
		prevMap[k] = map[string]any{
			"value_sats":        int64(p.ValueSats),
			"script_pubkey":     spk,
			"script_pubkey_hex": p.ScriptPubKeyHex,
		}
	}

	used := map[key]bool{}
	var totalIn int64
	vinOut := []map[string]any{}

	for _, in := range tx.Vin {
		k := key{Txid: in.Txid, Vout: int(in.Vout)}
		prev, ok := prevMap[k]
		if !ok {
			return jsonError("MISSING_PREVOUT", fmt.Sprintf("Missing prevout for input outpoint %s:%d", in.Txid, in.Vout)), 1
		}
		if used[k] {
			return jsonError("INCONSISTENT_PREVOUTS", fmt.Sprintf("Duplicated input outpoint %s:%d", in.Txid, in.Vout)), 1
		}
		used[k] = true

		totalIn += prev["value_sats"].(int64)

		scriptSigHex := hex.EncodeToString(in.ScriptSig)
		scriptAsm := disassembleScript(in.ScriptSig)

		prevSpk := prev["script_pubkey"].([]byte)
		inType, inAddr, wscriptAsm := classifyInputSpend(prevSpk, in.ScriptSig, in.Witness)

		entry := map[string]any{
			"txid":          in.Txid,
			"vout":          int(in.Vout),
			"sequence":      int(in.Sequence),
			"script_sig_hex": scriptSigHex,
			"script_asm":     scriptAsm,
			"witness":        func() []string { if tx.SegWit { return in.Witness }; return []string{} }(),
			"script_type":    inType,
			"address":        inAddr,
			"prevout": map[string]any{
				"value_sats":        prev["value_sats"].(int64),
				"script_pubkey_hex": prev["script_pubkey_hex"].(string),
			},
			"relative_timelock": relativeTimelock(uint32(in.Sequence)),
		}
		if wscriptAsm != nil && (inType == "p2wsh" || inType == "p2sh-p2wsh") {
			entry["witness_script_asm"] = *wscriptAsm
		}
		vinOut = append(vinOut, entry)
	}

	if len(prevMap) != len(used) {
		return jsonError("INCONSISTENT_PREVOUTS", "Fixture contains prevouts that do not match any input"), 1
	}

	var totalOut int64
	voutOut := []map[string]any{}
	unknownOutput := false
	dust := false

	for _, o := range tx.Vout {
		spkHex := hex.EncodeToString(o.ScriptPubKey)
		asm := disassembleScript(o.ScriptPubKey)
		stype, addr, extra := classifySPK(o.ScriptPubKey)

		totalOut += int64(o.ValueSats)
		if stype == "unknown" {
			unknownOutput = true
		}
		if stype != "op_return" && o.ValueSats < 546 {
			dust = true
		}

		entry := map[string]any{
			"n":               o.N,
			"value_sats":      int64(o.ValueSats),
			"script_pubkey_hex": spkHex,
			"script_asm":        asm,
			"script_type":       stype,
			"address":           addr,
		}
		for k, v := range extra {
			entry[k] = v
		}
		voutOut = append(voutOut, entry)
	}

	fee := totalIn - totalOut
	if fee < 0 {
		return jsonError("INVALID_ACCOUNTING", "total_output_sats exceeds total_input_sats"), 1
	}
	feeRate := 0.0
	if tx.VBytes > 0 {
		feeRate = float64(fee) / float64(tx.VBytes)
	}

	rbf := isRBF(tx.Vin)
	ltType, ltVal := locktimeTypeValue(tx.Locktime)
	segwitSavings := computeSegwitSavings(tx.SegWit, tx.WitnessBytes, tx.NonWitnessBytesSavings, tx.SizeBytes)

	warnings := []map[string]any{}
	if fee > 1_000_000 || feeRate > 200 {
		warnings = append(warnings, map[string]any{"code": "HIGH_FEE"})
	}
	if dust {
		warnings = append(warnings, map[string]any{"code": "DUST_OUTPUT"})
	}
	if unknownOutput {
		warnings = append(warnings, map[string]any{"code": "UNKNOWN_OUTPUT_SCRIPT"})
	}
	if rbf {
		warnings = append(warnings, map[string]any{"code": "RBF_SIGNALING"})
	}

	out := map[string]any{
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
	}

	b, _ := json.Marshal(out)
	return b, 0
}

func parseTx(raw []byte) (*ParsedTx, error) {
	cur := NewCursor(raw)
	version, err := cur.u32le()
	if err != nil {
		return nil, err
	}

	segwit := false
	markerFlag := []byte{}
	if cur.remaining() >= 2 {
		if cur.B[cur.I] == 0x00 && cur.B[cur.I+1] >= 0x01 {
			segwit = true
			markerFlag, err = cur.take(2)
			if err != nil {
				return nil, err
			}
		}
	}

	vinCnt, _, err := readVarInt(cur)
	if err != nil {
		return nil, err
	}
	vin := make([]ParsedInput, 0, vinCnt)

	for i := 0; i < int(vinCnt); i++ {
		prev, err := cur.take(32)
		if err != nil {
			return nil, err
		}
		vout, err := cur.u32le()
		if err != nil {
			return nil, err
		}
		slen, _, err := readVarInt(cur)
		if err != nil {
			return nil, err
		}
		ss, err := cur.take(int(slen))
		if err != nil {
			return nil, err
		}
		seq, err := cur.u32le()
		if err != nil {
			return nil, err
		}

		in := ParsedInput{
			PrevTxidLE: prev,
			Txid:       revHex(prev),
			Vout:       vout,
			ScriptSig:  ss,
			Sequence:   seq,
			Witness:    []string{},
		}
		vin = append(vin, in)
	}

	voutCnt, _, err := readVarInt(cur)
	if err != nil {
		return nil, err
	}
	vout := make([]ParsedOutput, 0, voutCnt)
	for n := 0; n < int(voutCnt); n++ {
		val, err := cur.u64le()
		if err != nil {
			return nil, err
		}
		plen, _, err := readVarInt(cur)
		if err != nil {
			return nil, err
		}
		spk, err := cur.take(int(plen))
		if err != nil {
			return nil, err
		}
		vout = append(vout, ParsedOutput{N: n, ValueSats: val, ScriptPubKey: spk})
	}

	witnessStackBytes := 0
	if segwit {
		for i := range vin {
			itemCnt, itemCntSz, err := readVarInt(cur)
			if err != nil {
				return nil, err
			}
			witnessStackBytes += itemCntSz
			items := make([]string, 0, itemCnt)
			for k := 0; k < int(itemCnt); k++ {
				ln, lnSz, err := readVarInt(cur)
				if err != nil {
					return nil, err
				}
				witnessStackBytes += lnSz
				it, err := cur.take(int(ln))
				if err != nil {
					return nil, err
				}
				witnessStackBytes += int(ln)
				items = append(items, hex.EncodeToString(it))
			}
			vin[i].Witness = items
		}
	}

	locktime, err := cur.u32le()
	if err != nil {
		return nil, err
	}

	if cur.remaining() != 0 {
		return nil, errors.New("Trailing bytes after transaction")
	}

	stripped := buildStrippedTxBytes(version, vin, vout, locktime)
	txid := revHex(hash256(stripped))

	var wtxidPtr *string
	if segwit {
		w := revHex(hash256(raw))
		wtxidPtr = &w
	}

	totalBytes := len(raw)
	strippedSize := len(stripped)

	var witnessBytes int
	var weight int
	var vbytes int
	var baseSavings int

	if !segwit {
		witnessBytes = 0
		weight = totalBytes * 4
		vbytes = totalBytes
		baseSavings = totalBytes
	} else {
		witnessBytes = totalBytes - strippedSize
		weight = strippedSize*4 + witnessBytes
		vbytes = (weight + 3) / 4
		baseSavings = strippedSize
	}

	return &ParsedTx{
		Version:   version,
		SegWit:    segwit,
		Txid:      txid,
		WTXID:     wtxidPtr,
		Locktime:  locktime,
		Vin:       vin,
		Vout:      vout,
		SizeBytes: totalBytes,
		Weight:    weight,
		VBytes:    vbytes,
		WitnessBytes: witnessBytes,
		NonWitnessBytesSavings: baseSavings,
		Raw:      raw,
		Stripped: stripped,
		MarkerFlag: markerFlag,
	}, nil
}

func buildStrippedTxBytes(version uint32, vin []ParsedInput, vout []ParsedOutput, locktime uint32) []byte {
	var b []byte
	b = append(b, byte(version), byte(version>>8), byte(version>>16), byte(version>>24))
	b = append(b, encodeVarInt(uint64(len(vin)))...)
	for _, in := range vin {
		b = append(b, in.PrevTxidLE...)
		v := in.Vout
		b = append(b, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
		b = append(b, encodeVarInt(uint64(len(in.ScriptSig)))...)
		b = append(b, in.ScriptSig...)
		s := in.Sequence
		b = append(b, byte(s), byte(s>>8), byte(s>>16), byte(s>>24))
	}
	b = append(b, encodeVarInt(uint64(len(vout)))...)
	for _, o := range vout {
		val := o.ValueSats
		b = append(b,
			byte(val), byte(val>>8), byte(val>>16), byte(val>>24),
			byte(val>>32), byte(val>>40), byte(val>>48), byte(val>>56),
		)
		b = append(b, encodeVarInt(uint64(len(o.ScriptPubKey)))...)
		b = append(b, o.ScriptPubKey...)
	}
	b = append(b, byte(locktime), byte(locktime>>8), byte(locktime>>16), byte(locktime>>24))
	return b
}

// Script disassembly + classification 
func opcodeName(op byte) string {
	switch op {
	case 0x00:
		return "OP_0"
	case 0x4c:
		return "OP_PUSHDATA1"
	case 0x4d:
		return "OP_PUSHDATA2"
	case 0x4e:
		return "OP_PUSHDATA4"
	case 0x4f:
		return "OP_1NEGATE"
	case 0x50:
		return "OP_RESERVED"
	case 0x61:
		return "OP_NOP"
	case 0x63:
		return "OP_IF"
	case 0x64:
		return "OP_NOTIF"
	case 0x67:
		return "OP_ELSE"
	case 0x68:
		return "OP_ENDIF"
	case 0x69:
		return "OP_VERIFY"
	case 0x6a:
		return "OP_RETURN"
	case 0x76:
		return "OP_DUP"
	case 0xa9:
		return "OP_HASH160"
	case 0x87:
		return "OP_EQUAL"
	case 0x88:
		return "OP_EQUALVERIFY"
	case 0xac:
		return "OP_CHECKSIG"
	case 0xae:
		return "OP_CHECKMULTISIG"
	case 0xb1:
		return "OP_CHECKLOCKTIMEVERIFY"
	case 0xb2:
		return "OP_CHECKSEQUENCEVERIFY"
	}
	if op >= 0x51 && op <= 0x60 {
		return fmt.Sprintf("OP_%d", int(op-0x50))
	}
	return fmt.Sprintf("OP_UNKNOWN_0x%02x", op)
}

func disassembleScript(script []byte) string {
	if len(script) == 0 {
		return ""
	}
	out := []string{}
	i := 0
	for i < len(script) {
		op := script[i]
		i++

		if op >= 0x01 && op <= 0x4b {
			ln := int(op)
			if i+ln > len(script) {
				out = append(out, fmt.Sprintf("OP_UNKNOWN_0x%02x", op))
				break
			}
			data := script[i : i+ln]
			i += ln
			out = append(out, fmt.Sprintf("OP_PUSHBYTES_%d", ln))
			out = append(out, hex.EncodeToString(data))
			continue
		}

		if op == 0x4c {
			if i+1 > len(script) {
				out = append(out, "OP_PUSHDATA1")
				break
			}
			ln := int(script[i])
			i++
			if i+ln > len(script) {
				out = append(out, "OP_PUSHDATA1")
				break
			}
			data := script[i : i+ln]
			i += ln
			out = append(out, "OP_PUSHDATA1")
			out = append(out, hex.EncodeToString(data))
			continue
		}

		if op == 0x4d {
			if i+2 > len(script) {
				out = append(out, "OP_PUSHDATA2")
				break
			}
			ln := int(script[i]) | int(script[i+1])<<8
			i += 2
			if i+ln > len(script) {
				out = append(out, "OP_PUSHDATA2")
				break
			}
			data := script[i : i+ln]
			i += ln
			out = append(out, "OP_PUSHDATA2")
			out = append(out, hex.EncodeToString(data))
			continue
		}

		if op == 0x4e {
			if i+4 > len(script) {
				out = append(out, "OP_PUSHDATA4")
				break
			}
			ln := int(script[i]) | int(script[i+1])<<8 | int(script[i+2])<<16 | int(script[i+3])<<24
			i += 4
			if i+ln > len(script) {
				out = append(out, "OP_PUSHDATA4")
				break
			}
			data := script[i : i+ln]
			i += ln
			out = append(out, "OP_PUSHDATA4")
			out = append(out, hex.EncodeToString(data))
			continue
		}

		out = append(out, opcodeName(op))
	}
	return stringsJoin(out, " ")
}

func stringsJoin(parts []string, sep string) string {
	if len(parts) == 0 {
		return ""
	}
	n := 0
	for _, s := range parts {
		n += len(s)
	}
	n += (len(parts) - 1) * len(sep)
	var b []byte
	b = make([]byte, 0, n)
	for i, s := range parts {
		if i > 0 {
			b = append(b, sep...)
		}
		b = append(b, s...)
	}
	return string(b)
}

func classifySPK(script []byte) (string, any, map[string]any) {
	extra := map[string]any{}

	// p2pkh
	if len(script) == 25 && script[0] == 0x76 && script[1] == 0xa9 && script[2] == 0x14 && script[23] == 0x88 && script[24] == 0xac {
		h160 := script[3:23]
		addr := base58Check(0x00, h160)
		return "p2pkh", addr, extra
	}

	// p2sh
	if len(script) == 23 && script[0] == 0xa9 && script[1] == 0x14 && script[22] == 0x87 {
		h160 := script[2:22]
		addr := base58Check(0x05, h160)
		return "p2sh", addr, extra
	}

	// p2wpkh
	if len(script) == 22 && script[0] == 0x00 && script[1] == 0x14 {
		prog := script[2:22]
		return "p2wpkh", segwitAddr("bc", 0, prog), extra
	}

	// p2wsh
	if len(script) == 34 && script[0] == 0x00 && script[1] == 0x20 {
		prog := script[2:34]
		return "p2wsh", segwitAddr("bc", 0, prog), extra
	}

	// p2tr
	if len(script) == 34 && script[0] == 0x51 && script[1] == 0x20 {
		prog := script[2:34]
		return "p2tr", segwitAddr("bc", 1, prog), extra
	}

	// op_return
	if len(script) >= 1 && script[0] == 0x6a {
		payloadHex := extractOpReturnPayloadHex(script)
		extra["op_return_data_hex"] = payloadHex
		extra["op_return_data_utf8"] = tryUTF8FromHex(payloadHex)
		proto := "unknown"
		if stringsHasPrefix(payloadHex, "6f6d6e69") {
			proto = "omni"
		} else if stringsHasPrefix(payloadHex, "0109f91102") {
			proto = "opentimestamps"
		}
		extra["op_return_protocol"] = proto
		return "op_return", nil, extra
	}

	return "unknown", nil, extra
}

func stringsHasPrefix(s, p string) bool {
	if len(s) < len(p) {
		return false
	}
	return s[:len(p)] == p
}

func tryUTF8FromHex(h string) any {
	if h == "" {
		return ""
	}
	b, err := hex.DecodeString(h)
	if err != nil {
		return nil
	}
	
	for _, x := range b {
		if x == 0 {
		}
	}
	return string(b)
}

func extractOpReturnPayloadHex(script []byte) string {
	if len(script) == 0 || script[0] != 0x6a {
		return ""
	}
	i := 1
	chunks := []byte{}
	for i < len(script) {
		op := script[i]
		i++
		if op >= 0x01 && op <= 0x4b {
			ln := int(op)
			if i+ln > len(script) {
				break
			}
			chunks = append(chunks, script[i:i+ln]...)
			i += ln
			continue
		}
		if op == 0x4c {
			if i+1 > len(script) {
				break
			}
			ln := int(script[i])
			i++
			if i+ln > len(script) {
				break
			}
			chunks = append(chunks, script[i:i+ln]...)
			i += ln
			continue
		}
		if op == 0x4d {
			if i+2 > len(script) {
				break
			}
			ln := int(script[i]) | int(script[i+1])<<8
			i += 2
			if i+ln > len(script) {
				break
			}
			chunks = append(chunks, script[i:i+ln]...)
			i += ln
			continue
		}
		if op == 0x4e {
			if i+4 > len(script) {
				break
			}
			ln := int(script[i]) | int(script[i+1])<<8 | int(script[i+2])<<16 | int(script[i+3])<<24
			i += 4
			if i+ln > len(script) {
				break
			}
			chunks = append(chunks, script[i:i+ln]...)
			i += ln
			continue
		}
		// ignore other opcodes
	}
	return hex.EncodeToString(chunks)
}

func extractLastPush(script []byte) []byte {
	i := 0
	var last []byte
	for i < len(script) {
		op := script[i]
		i++
		if op >= 0x01 && op <= 0x4b {
			ln := int(op)
			if i+ln > len(script) {
				return last
			}
			last = script[i : i+ln]
			i += ln
			continue
		}
		if op == 0x4c {
			if i+1 > len(script) {
				return last
			}
			ln := int(script[i])
			i++
			if i+ln > len(script) {
				return last
			}
			last = script[i : i+ln]
			i += ln
			continue
		}
		if op == 0x4d {
			if i+2 > len(script) {
				return last
			}
			ln := int(script[i]) | int(script[i+1])<<8
			i += 2
			if i+ln > len(script) {
				return last
			}
			last = script[i : i+ln]
			i += ln
			continue
		}
		if op == 0x4e {
			if i+4 > len(script) {
				return last
			}
			ln := int(script[i]) | int(script[i+1])<<8 | int(script[i+2])<<16 | int(script[i+3])<<24
			i += 4
			if i+ln > len(script) {
				return last
			}
			last = script[i : i+ln]
			i += ln
			continue
		}
	}
	return last
}

func classifyInputSpend(prevSPK []byte, scriptSig []byte, witness []string) (string, any, *string) {
	prevType, prevAddr, _ := classifySPK(prevSPK)
	var wscriptAsm *string

	switch prevType {
	case "p2pkh":
		return "p2pkh", prevAddr, nil
	case "p2wpkh":
		return "p2wpkh", prevAddr, nil
	case "p2wsh":
		if len(witness) >= 1 {
			ws, err := hex.DecodeString(witness[len(witness)-1])
			if err == nil {
				asm := disassembleScript(ws)
				wscriptAsm = &asm
			} else {
				empty := ""
				wscriptAsm = &empty
			}
		}
		return "p2wsh", prevAddr, wscriptAsm
	case "p2tr":
		if len(witness) == 1 {
			return "p2tr_keypath", prevAddr, nil
		}
		if len(witness) >= 2 {
			cb, err := hex.DecodeString(witness[len(witness)-1])
			if err == nil && len(cb) > 0 && (cb[0] == 0xC0 || cb[0] == 0xC1) {
				return "p2tr_scriptpath", prevAddr, nil
			}
		}
		return "unknown", prevAddr, nil
	case "p2sh":
		redeem := extractLastPush(scriptSig)
		if redeem != nil {
			if len(redeem) == 22 && redeem[0] == 0x00 && redeem[1] == 0x14 {
				return "p2sh-p2wpkh", prevAddr, nil
			}
			if len(redeem) == 34 && redeem[0] == 0x00 && redeem[1] == 0x20 {
				if len(witness) >= 1 {
					ws, err := hex.DecodeString(witness[len(witness)-1])
					if err == nil {
						asm := disassembleScript(ws)
						wscriptAsm = &asm
					} else {
						empty := ""
						wscriptAsm = &empty
					}
				}
				return "p2sh-p2wsh", prevAddr, wscriptAsm
			}
		}
		return "unknown", prevAddr, nil
	case "op_return":
		return "unknown", nil, nil
	default:
		return "unknown", prevAddr, nil
	}
}

func isRBF(vin []ParsedInput) bool {
	for _, in := range vin {
		if in.Sequence < 0xFFFFFFFE {
			return true
		}
	}
	return false
}

func locktimeTypeValue(locktime uint32) (string, int) {
	if locktime == 0 {
		return "none", 0
	}
	if locktime < 500_000_000 {
		return "block_height", int(locktime)
	}
	return "unix_timestamp", int(locktime)
}

func relativeTimelock(seq uint32) map[string]any {
	const disable = 1 << 31
	const typ = 1 << 22
	const mask = 0xFFFF
	if (seq & disable) != 0 {
		return map[string]any{"enabled": false}
	}
	val := int(seq & mask)
	if (seq & typ) != 0 {
		return map[string]any{"enabled": true, "type": "time", "value": val * 512}
	}
	return map[string]any{"enabled": true, "type": "blocks", "value": val}
}

func computeSegwitSavings(segwit bool, witnessBytes int, baseSize int, totalBytes int) any {
	if !segwit {
		return nil
	}
	weightActual := baseSize*4 + witnessBytes
	weightLegacy := totalBytes * 4
	pct := 0.0
	if weightLegacy > 0 {
		pct = float64(weightLegacy-weightActual) / float64(weightLegacy) * 100.0
	}
	return map[string]any{
		"witness_bytes":          witnessBytes,
		"non_witness_bytes":      baseSize,
		"total_bytes":            totalBytes,
		"weight_actual":          weightActual,
		"weight_if_legacy":       weightLegacy,
		"savings_pct":            round2(pct),
	}
}

func round2(x float64) float64 {
	s := fmt.Sprintf("%.2f", x)
	var y float64
	_, _ = fmt.Sscanf(s, "%f", &y)
	return y
}