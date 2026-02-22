package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
)

type ErrObj struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type StdError struct {
	OK    bool   `json:"ok"`
	Error ErrObj `json:"error"`
}

func jsonError(code, msg string) []byte {
	b, _ := json.Marshal(StdError{
		OK: false,
		Error: ErrObj{
			Code:    code,
			Message: msg,
		},
	})
	return b
}

func ensureOutDir() error {
	return os.MkdirAll("out", 0o755)
}

func sha256Once(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

func hash256(b []byte) []byte {
	return sha256Once(sha256Once(b))
}

func revHex(b []byte) string {
	r := make([]byte, len(b))
	for i := range b {
		r[i] = b[len(b)-1-i]
	}
	return hex.EncodeToString(r)
}

func readAll(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func readText(path string) (string, error) {
	b, err := readAll(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func hexToBytesStrict(h string) ([]byte, error) {
	if strings.HasPrefix(h, "0x") || strings.HasPrefix(h, "0X") {
		return nil, errors.New("raw_tx must not have 0x prefix")
	}
	h = strings.TrimSpace(h)
	if len(h)%2 != 0 {
		return nil, errors.New("hex string must have even length")
	}
	return hex.DecodeString(h)
}

type Cursor struct {
	B []byte
	I int
}

func NewCursor(b []byte) *Cursor { return &Cursor{B: b, I: 0} }

func (c *Cursor) remaining() int { return len(c.B) - c.I }

func (c *Cursor) take(n int) ([]byte, error) {
	if c.I+n > len(c.B) {
		return nil, errors.New("Unexpected EOF")
	}
	out := c.B[c.I : c.I+n]
	c.I += n
	return out, nil
}

func (c *Cursor) u8() (byte, error) {
	b, err := c.take(1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

func (c *Cursor) u16le() (uint16, error) {
	b, err := c.take(2)
	if err != nil {
		return 0, err
	}
	return uint16(b[0]) | uint16(b[1])<<8, nil
}

func (c *Cursor) u32le() (uint32, error) {
	b, err := c.take(4)
	if err != nil {
		return 0, err
	}
	return uint32(b[0]) |
		uint32(b[1])<<8 |
		uint32(b[2])<<16 |
		uint32(b[3])<<24, nil
}

func (c *Cursor) u64le() (uint64, error) {
	b, err := c.take(8)
	if err != nil {
		return 0, err
	}
	return uint64(b[0]) |
		uint64(b[1])<<8 |
		uint64(b[2])<<16 |
		uint64(b[3])<<24 |
		uint64(b[4])<<32 |
		uint64(b[5])<<40 |
		uint64(b[6])<<48 |
		uint64(b[7])<<56, nil
}

// Bitcoin CompactSize
func readVarInt(c *Cursor) (uint64, int, error) {
	fb, err := c.u8()
	if err != nil {
		return 0, 0, err
	}
	if fb < 0xFD {
		return uint64(fb), 1, nil
	}
	if fb == 0xFD {
		v, err := c.u16le()
		return uint64(v), 3, err
	}
	if fb == 0xFE {
		v, err := c.u32le()
		return uint64(v), 5, err
	}
	v, err := c.u64le()
	return v, 9, err
}

func encodeVarInt(n uint64) []byte {
	if n < 0xFD {
		return []byte{byte(n)}
	}
	if n <= 0xFFFF {
		return append([]byte{0xFD}, byte(n), byte(n>>8))
	}
	if n <= 0xFFFFFFFF {
		return []byte{0xFE, byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)}
	}
	return []byte{
		0xFF,
		byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24),
		byte(n >> 32), byte(n >> 40), byte(n >> 48), byte(n >> 56),
	}
}

func main() {
	// Unified binary:
	//   go run ./chain_lens <fixture.json>
	//   go run ./chain_lens --block <blk.dat> <rev.dat> <xor.dat>
	args := os.Args
	if len(args) < 2 {
		os.Stdout.Write(jsonError("INVALID_ARGS", "Usage: chain_lens <fixture.json> or chain_lens --block <blk> <rev> <xor>"))
		os.Exit(1)
	}

	if args[1] == "--block" {
		if len(args) < 5 {
			os.Stdout.Write(jsonError("INVALID_ARGS", "Block mode requires: --block <blk.dat> <rev.dat> <xor.dat>"))
			os.Exit(1)
		}
		blk, rev, xor := args[2], args[3], args[4]
		if err := ensureOutDir(); err != nil {
			os.Stdout.Write(jsonError("IO_ERROR", err.Error()))
			os.Exit(1)
		}
		out, code := runBlockMode(blk, rev, xor)
		if code != 0 {
			os.Stdout.Write(out)
			os.Exit(1)
		}
		os.Exit(0)
	}

	// tx mode
	fixture := args[1]
	if err := ensureOutDir(); err != nil {
		os.Stdout.Write(jsonError("IO_ERROR", err.Error()))
		os.Exit(1)
	}

	out, code := runTxMode(fixture)
	if code != 0 {
		os.Stdout.Write(out)
		os.Exit(1)
	}

	// write out/<txid>.json just like your cli.sh did
	var obj map[string]any
	_ = json.Unmarshal(out, &obj)
	txid, _ := obj["txid"].(string)
	if txid == "" {
		os.Stdout.Write(out)
		os.Exit(1)
	}
	p := filepath.Join("out", txid+".json")
	_ = os.WriteFile(p, out, 0o644)
	os.Stdout.Write(out)
}

//
// Small helpers used in multiple files
//

func b58Encode(b []byte) string {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	n := new(big.Int).SetBytes(b)
	zero := big.NewInt(0)
	base := big.NewInt(58)

	var res []byte
	for n.Cmp(zero) > 0 {
		q := new(big.Int)
		r := new(big.Int)
		q.QuoRem(n, base, r)
		res = append(res, alphabet[r.Int64()])
		n = q
	}

	// leading zeroes
	pad := 0
	for _, c := range b {
		if c == 0 {
			pad++
		} else {
			break
		}
	}
	for i := 0; i < pad; i++ {
		res = append(res, '1')
	}

	// reverse
	for i, j := 0, len(res)-1; i < j; i, j = i+1, j-1 {
		res[i], res[j] = res[j], res[i]
	}
	return string(res)
}

func base58Check(prefix byte, payload []byte) string {
	data := append([]byte{prefix}, payload...)
	chk := hash256(data)[:4]
	return b58Encode(append(data, chk...))
}

const bechCharset = "qpzry9x8gf2tvdw0s3jn54khce6mua7l"

func bech32Polymod(values []int) int {
	gen := []int{0x3b6a57b2, 0x26508e6d, 0x1ea119fa, 0x3d4233dd, 0x2a1462b3}
	chk := 1
	for _, v := range values {
		b := chk >> 25
		chk = ((chk & 0x1ffffff) << 5) ^ v
		for i := 0; i < 5; i++ {
			if ((b >> i) & 1) == 1 {
				chk ^= gen[i]
			}
		}
	}
	return chk
}

func bech32HrpExpand(hrp string) []int {
	out := make([]int, 0, len(hrp)*2+1)
	for _, r := range hrp {
		out = append(out, int(r>>5))
	}
	out = append(out, 0)
	for _, r := range hrp {
		out = append(out, int(r&31))
	}
	return out
}

func bech32CreateChecksum(hrp string, data []int, spec string) []int {
	constBech32 := 1
	constBech32m := 0x2bc830a3
	constant := constBech32
	if spec == "bech32m" {
		constant = constBech32m
	}
	values := append(bech32HrpExpand(hrp), data...)
	values = append(values, 0, 0, 0, 0, 0, 0)
	pm := bech32Polymod(values) ^ constant

	out := make([]int, 6)
	for i := 0; i < 6; i++ {
		out[i] = (pm >> (5 * (5 - i))) & 31
	}
	return out
}

func bech32Encode(hrp string, data []int, spec string) string {
	chk := bech32CreateChecksum(hrp, data, spec)
	combined := append(data, chk...)
	var sb strings.Builder
	sb.WriteString(hrp)
	sb.WriteByte('1')
	for _, v := range combined {
		sb.WriteByte(bechCharset[v])
	}
	return sb.String()
}

func convertBits(data []byte, fromBits, toBits int, pad bool) ([]int, bool) {
	acc := 0
	bits := 0
	ret := []int{}
	maxv := (1 << toBits) - 1
	for _, b := range data {
		if int(b) < 0 || (int(b)>>fromBits) != 0 {
			return nil, false
		}
		acc = (acc << fromBits) | int(b)
		bits += fromBits
		for bits >= toBits {
			bits -= toBits
			ret = append(ret, (acc>>bits)&maxv)
		}
	}
	if pad {
		if bits != 0 {
			ret = append(ret, (acc<<(toBits-bits))&maxv)
		}
	} else {
		if bits >= fromBits {
			return nil, false
		}
		if ((acc << (toBits - bits)) & maxv) != 0 {
			return nil, false
		}
	}
	return ret, true
}

func segwitAddr(hrp string, witver int, witprog []byte) string {
	spec := "bech32"
	if witver != 0 {
		spec = "bech32m"
	}
	data5, _ := convertBits(witprog, 8, 5, true)
	full := append([]int{witver}, data5...)
	return bech32Encode(hrp, full, spec)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func mustFile(p string) error {
	if !fileExists(p) {
		return fmt.Errorf("file not found: %s", p)
	}
	return nil
}