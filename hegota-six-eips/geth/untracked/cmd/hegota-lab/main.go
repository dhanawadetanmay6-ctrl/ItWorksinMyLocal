// Command hegota-lab is an evidence harness for the XDC Hegota six-EIP work.
// It generates a chain-51 PoS genesis and drives real transactions against a
// running geth node: transactions go in over eth_sendRawTransaction and blocks
// are produced through the testing_commitBlockV1 Engine-API-adjacent method.
// It is lab tooling, not part of the geth client.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rlp"
	"github.com/holiman/uint256"
)

var keys = map[string]string{
	"s1": "b71c71a67e1177ad4e901695e1b4b9ee17ae16c6668d313eac2f96dbcda3f291", // fee recipient
	"u1": "8a1f9a8f95be41cd7ccb6168179afb4504aefe388d1e14474d32c45c72ce7b7a", // legacy tx sender
	"f1": "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318", // frame-tx sender
	"k1": "c85ef7d79691fe79573b1a7064c19c1a9819ebdbd1faaab1a8ec92344438aaf4", // keyed-nonce sender
	"c1": "45a915e4d060149eb4365960e6a7a45f334393093061116b197e3240065ff2d8", // account that carries code
	"d1": "6370fd033278c143179d81c5526140625662b8daa446c22ee2d73db3707e620c", // deployer
}

const chainID = 51

func ecdsaKey(name string) *ecdsa.PrivateKey {
	k, err := crypto.HexToECDSA(keys[name])
	if err != nil {
		panic(err)
	}
	return k
}

func addrOf(name string) common.Address {
	return crypto.PubkeyToAddress(ecdsaKey(name).PublicKey)
}

// ---- genesis ----

func genCmd(args []string) {
	fs := flag.NewFlagSet("gen", flag.ExitOnError)
	out := fs.String("out", "genesis.json", "output genesis path")
	bogota := fs.Uint64("bogota", 0, "bogotaTime (unix seconds)")
	keyed := fs.Uint64("keyed", 0, "keyedNonceTime (unix seconds)")
	fs.Parse(args)

	alloc := map[string]any{}
	for _, name := range []string{"s1", "u1", "f1", "k1", "c1", "d1"} {
		alloc[addrOf(name).Hex()] = map[string]any{
			"balance": "0x33b2e3c9fd0803ce8000000",
		}
	}
	alloc[addrOf("c1").Hex()] = map[string]any{
		"balance": "0x33b2e3c9fd0803ce8000000",
		"code":    "0x600160005500",
	}
	alloc[types.RecentRootAddress.Hex()] = map[string]any{
		"balance": "0x0",
		"code":    "0x" + hex.EncodeToString(types.RecentRootCode),
	}
	alloc[types.NonceManagerAddress.Hex()] = map[string]any{
		"balance": "0x0",
		"code":    "0x" + hex.EncodeToString(types.NonceManagerCode),
	}
	cfg := map[string]any{
		"chainId":                       51,
		"homesteadBlock":                0,
		"eip150Block":                   0,
		"eip155Block":                   0,
		"eip158Block":                   0,
		"byzantiumBlock":                0,
		"constantinopleBlock":           0,
		"petersburgBlock":               0,
		"istanbulBlock":                 0,
		"berlinBlock":                   0,
		"londonBlock":                   0,
		"terminalTotalDifficulty":       0,
		"terminalTotalDifficultyPassed": true,
		"shanghaiTime":                  0,
		"cancunTime":                    0,
		"pragueTime":                    0,
		"osakaTime":                     0,
		"amsterdamTime":                 0,
		"bogotaTime":                    *bogota,
		"keyedNonceTime":                *keyed,
		"blobSchedule": map[string]any{
			"cancun": map[string]any{"target": 3, "max": 6, "baseFeeUpdateFraction": 3338477},
			"prague": map[string]any{"target": 6, "max": 9, "baseFeeUpdateFraction": 5007716},
			"osaka":  map[string]any{"target": 6, "max": 9, "baseFeeUpdateFraction": 5007716},
		},
	}
	g := map[string]any{
		"config":     cfg,
		"nonce":      "0x0",
		"timestamp":  "0x0",
		"extraData":  "0x",
		"gasLimit":   "0x3938700",
		"difficulty": "0x0",
		"mixHash":    "0x0000000000000000000000000000000000000000000000000000000000000000",
		"coinbase":   "0x0000000000000000000000000000000000000000",
		"alloc":      alloc,
	}
	b, _ := json.MarshalIndent(g, "", "  ")
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		panic(err)
	}
	fmt.Printf("genesis written to %s\n", *out)
	for _, n := range []string{"s1", "u1", "f1", "k1", "c1", "d1"} {
		fmt.Printf("%s %s\n", n, addrOf(n).Hex())
	}
}

// ---- JSON-RPC + JWT ----

type rpcConn struct {
	url  string
	http *http.Client
	jwt  []byte
}

func jwtToken(secret []byte) string {
	enc := base64.RawURLEncoding
	h, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	now := time.Now().Unix()
	p, _ := json.Marshal(map[string]int64{"iat": now})
	if os.Getenv("JWT_IAT_PAST") != "" {
		p, _ = json.Marshal(map[string]int64{"iat": now - 3600})
	}
	unsigned := enc.EncodeToString(h) + "." + enc.EncodeToString(p)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(unsigned))
	return unsigned + "." + enc.EncodeToString(mac.Sum(nil))
}

func (c *rpcConn) call(method string, params []any, out any) error {
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
	body, _ := json.Marshal(req)
	r, _ := http.NewRequest("POST", c.url, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if c.jwt != nil {
		r.Header.Set("Authorization", "Bearer "+jwtToken(c.jwt))
	}
	resp, err := c.http.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var envelope struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("bad response %s: %w", string(raw), err)
	}
	if envelope.Error != nil {
		return fmt.Errorf("%s", envelope.Error.Message)
	}
	if out != nil {
		return json.Unmarshal(envelope.Result, out)
	}
	return nil
}

// ---- lab ----

type lab struct {
	pub    *rpcConn
	auth   *rpcConn
	c      *ethclient.Client
	ctx    context.Context
	non    map[common.Address]uint64
	ts     uint64
	num    uint64
	log    *os.File
	feeRec common.Address
	head   common.Hash
	auto   bool
}

func (l *lab) nonce(a common.Address) uint64 {
	if v, ok := l.non[a]; ok {
		return v
	}
	n, err := l.c.PendingNonceAt(l.ctx, a)
	if err != nil {
		panic(err)
	}
	l.non[a] = n
	return n
}

// commit builds the next block. txs == nil takes the transaction pool;
// otherwise the block contains exactly the supplied raw transactions.
func (l *lab) commit(txs [][]byte) error {
	if l.ts == 0 {
		var head struct {
			Hash string `json:"hash"`
			Time string `json:"timestamp"`
			Num  string `json:"number"`
		}
		if err := l.pub.call("eth_getBlockByNumber", []any{"latest", false}, &head); err != nil {
			return err
		}
		fmt.Sscanf(head.Time, "0x%x", &l.ts)
		fmt.Sscanf(head.Num, "0x%x", &l.num)
	}
	l.num++
	l.ts += 1
	if now := uint64(time.Now().Unix()); l.ts < now {
		l.ts = now
	}
	var rand common.Hash
	copy(rand[:], crypto.Keccak256([]byte(fmt.Sprintf("randao-%d", l.num))))
	attrs := map[string]any{
		"timestamp":             fmt.Sprintf("0x%x", l.ts),
		"prevRandao":            rand.Hex(),
		"suggestedFeeRecipient": l.feeRec.Hex(),
		"withdrawals":           []any{},
		"parentBeaconBlockRoot": common.Hash{}.Hex(),
		"slotNumber":            fmt.Sprintf("0x%x", l.num),
	}
	var arg any
	if txs != nil {
		list := make([]any, len(txs))
		for i, raw := range txs {
			list[i] = "0x" + hex.EncodeToString(raw)
		}
		arg = list
	}
	var head common.Hash
	if err := l.pub.call("testing_commitBlockV1", []any{attrs, arg, nil}, &head); err != nil {
		return err
	}
	time.Sleep(1200 * time.Millisecond)
	return nil
}

func (l *lab) mine() {
	if err := l.commit(nil); err != nil {
		panic(fmt.Sprintf("commitBlockV1: %v", err))
	}
}

// include puts tx into a block built from an explicit transaction list, which
// bypasses the transaction pool.
func (l *lab) include(name string, tx *types.Transaction) *types.Receipt {
	raw, err := tx.MarshalBinary()
	if err != nil {
		panic(err)
	}
	if err := l.commit([][]byte{raw}); err != nil {
		fmt.Printf("[REJECTED] %s tx=%s err=%v\n", name, tx.Hash().Hex(), err)
		fmt.Fprintf(l.log, "%s %s REJECTED %v\n", name, tx.Hash().Hex(), err)
		return nil
	}
	l.bumpNonce(tx)
	return l.receipt(name, tx)
}

// wireReceipt mirrors the RPC receipt JSON. Frame receipts are decoded here
// rather than through ethclient: the client-side FrameReceipt struct expects
// decimal uint64 for gasUsedExecution/gasUsedState, but the RPC encodes them
// as hex quantities, so ethclient fails to decode every frame receipt.
type wireFrameReceipt struct {
	Status           string `json:"status"`
	GasUsedExecution string `json:"gasUsedExecution"`
	GasUsedState     string `json:"gasUsedState"`
}

type wireReceipt struct {
	BlockNumber   string             `json:"blockNumber"`
	BlockHash     string             `json:"blockHash"`
	GasUsed       string             `json:"gasUsed"`
	Status        string             `json:"status"`
	Type          string             `json:"type"`
	Payer         string             `json:"payer"`
	FrameReceipts []wireFrameReceipt `json:"frameReceipts"`
}

func hexU64(s string) uint64 {
	v, err := strconv.ParseUint(strings.TrimPrefix(s, "0x"), 16, 64)
	if err != nil {
		return 0
	}
	return v
}

func (l *lab) receipt(name string, tx *types.Transaction) *types.Receipt {
	var r wireReceipt
	var err error
	for i := 0; i < 100; i++ {
		var raw json.RawMessage
		if err = l.pub.call("eth_getTransactionReceipt", []any{tx.Hash()}, &raw); err == nil && len(raw) > 4 {
			if err = json.Unmarshal(raw, &r); err == nil {
				break
			}
		}
		err = fmt.Errorf("receipt not available")
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		fmt.Printf("[FAIL] %s tx=%s not mined: %v\n", name, tx.Hash().Hex(), err)
		return nil
	}
	blockNum := hexU64(r.BlockNumber)
	blockTime := uint64(0)
	if h, herr := l.c.HeaderByNumber(l.ctx, new(big.Int).SetUint64(blockNum)); herr == nil {
		blockTime = h.Time
	}
	fmt.Printf("[OK] %s tx=%s type=0x%x block=%d time=%d gas=%d status=%d payer=%s\n", name, tx.Hash().Hex(), tx.Type(), blockNum, blockTime, hexU64(r.GasUsed), hexU64(r.Status), r.Payer)
	for i, fr := range r.FrameReceipts {
		fmt.Printf("     frame[%d] status=%d execGas=%d stateGas=%d\n", i, hexU64(fr.Status), hexU64(fr.GasUsedExecution), hexU64(fr.GasUsedState))
	}
	fmt.Fprintf(l.log, "%s %s type=0x%x block=%d time=%d gas=%d status=%d payer=%s\n", name, tx.Hash().Hex(), tx.Type(), blockNum, blockTime, hexU64(r.GasUsed), hexU64(r.Status), r.Payer)
	for i, fr := range r.FrameReceipts {
		fmt.Fprintf(l.log, "  frame[%d] status=%d execGas=%d stateGas=%d\n", i, hexU64(fr.Status), hexU64(fr.GasUsedExecution), hexU64(fr.GasUsedState))
	}
	out := &types.Receipt{Status: hexU64(r.Status), GasUsed: hexU64(r.GasUsed), BlockNumber: new(big.Int).SetUint64(blockNum)}
	for _, fr := range r.FrameReceipts {
		out.FrameReceipts = append(out.FrameReceipts, &types.FrameReceipt{Status: uint8(hexU64(fr.Status))})
	}
	return out
}

func (l *lab) send(name string, tx *types.Transaction) *types.Receipt {
	raw, err := tx.MarshalBinary()
	if err != nil {
		panic(err)
	}
	if err := l.pub.call("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}, nil); err != nil {
		fmt.Printf("[REJECTED] %s tx=%s err=%v\n", name, tx.Hash().Hex(), err)
		fmt.Fprintf(l.log, "%s %s REJECTED %v\n", name, tx.Hash().Hex(), err)
		return nil
	}
	l.bumpNonce(tx)
	l.mine()
	return l.receipt(name, tx)
}

// bumpNonce advances the cached account nonce only when the transaction
// consumed it: keyed-nonce frame transactions leave the account nonce intact.
func (l *lab) bumpNonce(tx *types.Transaction) {
	if ft := tx.FrameTxData(); ft != nil && len(ft.NonceKeys) != 0 {
		return
	}
	l.non[txSender(tx)]++
}

func (l *lab) chainNonce(a common.Address) uint64 {
	n, err := l.c.PendingNonceAt(l.ctx, a)
	if err != nil {
		return 0
	}
	return n
}

func txSender(tx *types.Transaction) common.Address {
	s, err := types.Sender(types.LatestSignerForChainID(big.NewInt(chainID)), tx)
	if err != nil {
		return common.Address{}
	}
	return s
}

func (l *lab) expectReject(name string, tx *types.Transaction) {
	raw, _ := tx.MarshalBinary()
	if tx.Type() == types.FrameTxType {
		if err := l.commit([][]byte{raw}); err != nil {
			fmt.Printf("[OK-REJECT] %s (block inclusion) err=%v\n", name, err)
			fmt.Fprintf(l.log, "%s REJECTED-BLOCK %v\n", name, err)
			return
		}
		l.bumpNonce(tx)
		if r := l.receipt(name+"-included", tx); r != nil {
			st := make([]uint8, 0, len(r.FrameReceipts))
			for _, fr := range r.FrameReceipts {
				st = append(st, fr.Status)
			}
			fmt.Printf("[INCLUDED-EXEC-FAIL] %s receipt status=%d frameStatuses=%v\n", name, r.Status, st)
			fmt.Fprintf(l.log, "%s INCLUDED status=%d frames=%v\n", name, r.Status, st)
			return
		}
		fmt.Printf("[FAIL] %s inclusion result unknown\n", name)
		return
	}
	err := l.pub.call("eth_sendRawTransaction", []any{"0x" + hex.EncodeToString(raw)}, nil)
	if err != nil {
		fmt.Printf("[OK-REJECT] %s (txpool) err=%v\n", name, err)
		fmt.Fprintf(l.log, "%s REJECTED-POOL %v\n", name, err)
		l.mine()
		return
	}
	fmt.Printf("[FAIL] %s was accepted but should have been rejected\n", name)
}

func signTx(name string, tx *types.Transaction) *types.Transaction {
	s, err := types.SignTx(tx, types.LatestSignerForChainID(big.NewInt(chainID)), ecdsaKey(name))
	if err != nil {
		panic(err)
	}
	return s
}

func frameTx(name string, nonceKeys []uint64, seq uint64, frames []types.Frame, maxFeeGwei, tipGwei int64) *types.Transaction {
	k := ecdsaKey(name)
	var nk []uint256.Int
	for _, v := range nonceKeys {
		var u uint256.Int
		u.SetUint64(v)
		nk = append(nk, u)
	}
	ft := &types.FrameTx{
		ChainID:   uint256.NewInt(chainID),
		NonceKeys: nk,
		NonceSeq:  seq,
		Sender:    crypto.PubkeyToAddress(k.PublicKey),
		Frames:    frames,
		Signatures: []types.FrameSignature{{
			Scheme:    types.FrameSigSchemeSecp256k1,
			Signature: make([]byte, 65),
		}},
		Fees: types.FrameFees{
			MaxFee:               uint256.NewInt(uint64(maxFeeGwei) * 1e9),
			MaxPriorityFeePerGas: uint256.NewInt(uint64(tipGwei) * 1e9),
		},
	}
	tx, err := types.SignFrameTx(k, types.NewTx(ft))
	if err != nil {
		panic(err)
	}
	return tx
}

func selfVerify(exec, state uint64) types.Frame {
	return types.Frame{
		Mode:   types.FrameModeVerify,
		Flags:  types.FrameFlagApproveScopeMask,
		Limits: types.FrameGasLimits{Execution: exec, State: state},
		Value:  new(uint256.Int),
	}
}

func callFrame(mode uint8, to common.Address, exec, state uint64, data []byte) types.Frame {
	return types.Frame{
		Mode:   mode,
		Target: &to,
		Limits: types.FrameGasLimits{Execution: exec, State: state},
		Value:  new(uint256.Int),
		Data:   data,
	}
}

var (
	sourceCode = []byte{0x60, 0x01, 0x60, 0x00, 0x55, 0x00}
	revertCode = []byte{0x60, 0x00, 0x60, 0x00, 0xfd}
	stopCode   = []byte{0x00}
)

// ecrecoverCaller forwards 128 bytes of calldata to ecRecover and stores the
// 32-byte output in slot 0 and RETURNDATASIZE in slot 1. The return buffer sits
// at 0x80, past the calldata copy, so an empty output (EIP-8151 rejection)
// reads as zero rather than as stale input.
func ecrecoverCaller() []byte {
	return []byte{
		0x60, 0x80, 0x60, 0x00, 0x60, 0x00, 0x37,
		0x60, 0x20, 0x60, 0x80, 0x60, 0x80, 0x60, 0x00, 0x60, 0x00, 0x60, 0x01, 0x5a, 0xf1,
		0x50,
		0x60, 0x80, 0x51, 0x60, 0x00, 0x55,
		0x3d, 0x60, 0x01, 0x55,
		0x00,
	}
}

func scfCaller(src common.Address) []byte {
	code := []byte{0x73}
	code = append(code, src[:]...)
	return append(code, 0xa7, 0x60, 0x00, 0x55, 0x00)
}

// initCode wraps runtime bytecode in a constructor that returns it.
func initCode(runtime []byte) []byte {
	n := len(runtime)
	code := []byte{0x61, byte(n >> 8), byte(n), 0x60, 0x0e, 0x60, 0x00, 0x39, 0x61, byte(n >> 8), byte(n), 0x60, 0x00, 0xf3}
	return append(code, runtime...)
}

func (l *lab) deploy(name string, runtime []byte) common.Address {
	code := initCode(runtime)
	n := l.nonce(addrOf(name))
	tx := signTx(name, types.NewContractCreation(n, big.NewInt(0), 3_000_000, big.NewInt(1e9), code))
	if l.send(name+"-deploy", tx) == nil {
		return common.Address{}
	}
	return crypto.CreateAddress(addrOf(name), n)
}

func (l *lab) code(a common.Address) []byte {
	b, err := l.c.CodeAt(l.ctx, a, nil)
	if err != nil {
		return nil
	}
	return b
}

func (l *lab) slotHash(a common.Address, key common.Hash) common.Hash {
	var out string
	if err := l.pub.call("eth_getStorageAt", []any{a.Hex(), key.Hex(), "latest"}, &out); err != nil {
		return common.Hash{}
	}
	return common.HexToHash(out)
}

func (l *lab) slot(a common.Address, slot uint64) common.Hash {
	var out string
	if err := l.pub.call("eth_getStorageAt", []any{a.Hex(), fmt.Sprintf("0x%x", slot), "latest"}, &out); err != nil {
		return common.Hash{}
	}
	return common.HexToHash(out)
}

func (l *lab) balance(a common.Address) *big.Int {
	b, _ := l.c.BalanceAt(l.ctx, a, nil)
	return b
}

func testCmd(args []string) {
	fs := flag.NewFlagSet("test", flag.ExitOnError)
	rpc := fs.String("rpc", "http://127.0.0.1:8545", "public RPC endpoint")
	auth := fs.String("auth", "http://127.0.0.1:8551", "authenticated engine RPC endpoint")
	jwt := fs.String("jwt", "jwt.hex", "JWT secret file (hex)")
	mode := fs.String("mode", "post", "post|pre")
	logPath := fs.String("log", "geth-lab.log", "evidence log path")
	fs.Parse(args)

	lf, _ := os.OpenFile(*logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	c, err := ethclient.Dial(*rpc)
	if err != nil {
		panic(err)
	}
	secret, _ := os.ReadFile(*jwt)
	secretBytes, _ := hex.DecodeString(strings.TrimSpace(string(secret)))
	l := &lab{
		pub:    &rpcConn{url: *rpc, http: http.DefaultClient},
		auth:   &rpcConn{url: *auth, http: http.DefaultClient, jwt: secretBytes},
		c:      c,
		ctx:    context.Background(),
		non:    map[common.Address]uint64{},
		log:    lf,
		feeRec: addrOf("s1"),
	}
	defer lf.Close()

	id, err := c.ChainID(l.ctx)
	fmt.Printf("eth_chainId = %v err=%v\n", id, err)
	bn, _ := c.BlockNumber(l.ctx)
	fmt.Printf("head block = %d\n", bn)
	fmt.Fprintf(lf, "=== run mode=%s chain=%v head=%d time=%s ===\n", *mode, id, bn, time.Now().UTC().Format(time.RFC3339))

	if *mode == "dev" {
		l.auto = true
		funder := addrOf("s1")
		for _, who := range []string{"u1", "f1", "k1", "c1", "d1"} {
			var txHash string
			if err := l.pub.call("eth_sendTransaction", []any{map[string]any{
				"from": funder.Hex(), "to": addrOf(who).Hex(), "value": "0x33b2e3c9fd0803ce8000000",
			}}, &txHash); err != nil {
				panic(fmt.Sprintf("fund %s: %v", who, err))
			}
			fmt.Printf("[EVIDENCE] funded %s via %s tx=%s\n", addrOf(who).Hex(), funder.Hex(), txHash)
		}
		time.Sleep(3 * time.Second)
		s1, _ := c.BalanceAt(l.ctx, addrOf("s1"), nil)
		fmt.Printf("[EVIDENCE] dev chain id=%v, funder=%s balance=%v\n", id, funder.Hex(), s1)
	}

	if *mode == "pre" {
		tx := frameTx("f1", nil, l.nonce(addrOf("f1")), []types.Frame{selfVerify(50_000, 100_000)}, 1_000_000, 1_000_000)
		l.expectReject("pre-fork-frame-tx", tx)
		to := addrOf("d1")
		t := types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(chainID), Nonce: l.nonce(addrOf("u1")), GasTipCap: big.NewInt(1e9), GasFeeCap: big.NewInt(100e9), Gas: 21000, To: &to, Value: big.NewInt(1)})
		l.send("pre-fork-legacy-transfer", signTx("u1", t))
		return
	}

	// 1. Legacy EIP-1559 compatibility + replay protection.
	to := addrOf("d1")
	before := l.balance(to)
	t := types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(chainID), Nonce: l.nonce(addrOf("u1")), GasTipCap: big.NewInt(1e9), GasFeeCap: big.NewInt(100e9), Gas: 21000, To: &to, Value: big.NewInt(1e15)})
	if r := l.send("legacy-1559-transfer", signTx("u1", t)); r != nil {
		fmt.Printf("[EVIDENCE] legacy transfer value delta = %v wei\n", new(big.Int).Sub(l.balance(to), before))
	}
	replay := types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(chainID), Nonce: l.nonce(addrOf("u1")) - 1, GasTipCap: big.NewInt(1e9), GasFeeCap: big.NewInt(100e9), Gas: 21000, To: &to, Value: big.NewInt(1)})
	l.expectReject("legacy-nonce-replay", signTx("u1", replay))
	wrong := types.NewTx(&types.DynamicFeeTx{ChainID: big.NewInt(1), Nonce: l.nonce(addrOf("u1")), GasTipCap: big.NewInt(1e9), GasFeeCap: big.NewInt(100e9), Gas: 21000, To: &to, Value: big.NewInt(1)})
	wrongSigned, _ := types.SignTx(wrong, types.LatestSignerForChainID(big.NewInt(1)), ecdsaKey("u1"))
	l.expectReject("wrong-chain-id-replay", wrongSigned)

	// 2. EIP-8141 minimal frame transaction.
	ft := frameTx("f1", nil, l.nonce(addrOf("f1")), []types.Frame{selfVerify(50_000, 100_000)}, 1_000_000, 1_000_000)
	l.include("eip8141-frame-self-verify", ft)

	// 3. EIP-8250 keyed nonce: first use, replay, next sequence.
	var key7 uint256.Int
	key7.SetUint64(7)
	slot7 := types.NonceSlot(addrOf("k1"), &key7)
	fmt.Printf("[EVIDENCE] 8250 nonce-manager=%s slot(sender k1,key 7)=%s code=%x\n", types.NonceManagerAddress.Hex(), slot7.Hex(), l.code(types.NonceManagerAddress))
	l.include("eip8250-keyed-nonce-seq0", frameTx("k1", []uint64{7}, 0, []types.Frame{selfVerify(50_000, 100_000)}, 1_000_000, 1_000_000))
	fmt.Printf("[EVIDENCE] 8250 after seq0 slot value=%s account nonce=%d\n", l.slotHash(types.NonceManagerAddress, slot7).Hex(), l.chainNonce(addrOf("k1")))
	l.expectReject("eip8250-keyed-nonce-replay-seq0", frameTx("k1", []uint64{7}, 0, []types.Frame{selfVerify(50_000, 100_000)}, 1_000_000, 1_000_000))
	l.include("eip8250-keyed-nonce-seq1", frameTx("k1", []uint64{7}, 1, []types.Frame{selfVerify(50_000, 100_000)}, 1_000_000, 1_000_000))
	fmt.Printf("[EVIDENCE] keyed-nonce sender account nonce = %d (unchanged by keyed txs)\n", l.chainNonce(addrOf("k1")))

	// 4. EIP-8298 SETCODEFROM.
	src := l.deploy("d1", sourceCode)
	if src != (common.Address{}) {
		scf := l.deploy("d1", scfCaller(src))
		before := l.code(scf)
		l.include("eip8298-setcodefrom", frameTx("f1", nil, l.nonce(addrOf("f1")), []types.Frame{
			selfVerify(50_000, 100_000),
			callFrame(types.FrameModeDefault, scf, 300_000, 200_000, nil),
		}, 1_000_000, 1_000_000))
		after := l.code(scf)
		fmt.Printf("[EVIDENCE] 8298 source=%s code=%x\n", src.Hex(), l.code(src))
		fmt.Printf("[EVIDENCE] 8298 caller=%s before=%x after=%x adopted=%v slot0=%s\n", scf.Hex(), before, after, bytes.Equal(after, l.code(src)), l.slot(scf, 0).Hex())
	}

	// 5. EIP-7906 ASSERT frames: a passing assertion keeps the body, a failing
	// one reverts the body but leaves the transaction valid.
	assertOk := l.deploy("d1", stopCode)
	if assertOk != (common.Address{}) {
		l.include("eip7906-assert-pass", frameTx("f1", nil, l.nonce(addrOf("f1")), []types.Frame{
			selfVerify(50_000, 100_000),
			callFrame(types.FrameModeAssert, assertOk, 200_000, 100_000, nil),
		}, 1_000_000, 1_000_000))
		rv := l.deploy("d1", revertCode)
		if rv != (common.Address{}) {
			r := l.include("eip7906-assert-revert", frameTx("f1", nil, l.nonce(addrOf("f1")), []types.Frame{
				selfVerify(50_000, 100_000),
				callFrame(types.FrameModeAssert, rv, 200_000, 100_000, nil),
			}, 1_000_000, 1_000_000))
			if r != nil {
				fmt.Printf("[EVIDENCE] 7906 failing ASSERT: tx status=%d (valid), failing frame status=%d\n", r.Status, r.FrameReceipts[1].Status)
			}
		}
	}

	// 6. EIP-8151 restricted ecRecover.
	caller := l.deploy("d1", ecrecoverCaller())
	if caller != (common.Address{}) {
		mkInput := func(signer string) []byte {
			h := crypto.Keccak256([]byte("hegota-8151"))
			sig, err := crypto.Sign(h, ecdsaKey(signer))
			if err != nil {
				panic(err)
			}
			in := make([]byte, 128)
			copy(in[0:32], h)
			in[63] = 27 + sig[64]
			copy(in[64:96], sig[0:32])
			copy(in[96:128], sig[32:64])
			return in
		}
		targets := []string{"u1", "c1"}
		if *mode == "dev" {
			targets = []string{"u1"}
		}
		for _, who := range targets {
			fmt.Printf("[EVIDENCE] 8151 target %s code=%x\n", addrOf(who).Hex(), l.code(addrOf(who)))
			l.include("eip8151-ecrecover-"+who, frameTx("f1", nil, l.nonce(addrOf("f1")), []types.Frame{
				selfVerify(50_000, 100_000),
				callFrame(types.FrameModeDefault, caller, 300_000, 300_000, mkInput(who)),
			}, 1_000_000, 1_000_000))
			fmt.Printf("[EVIDENCE] 8151 recovered=%s rds=%d\n", l.slot(caller, 0).Hex(), l.slot(caller, 1).Big().Uint64())
		}
	}

	// 7. EIP-8272 canonical contract + recent-root shaped validation frame.
	rr := l.code(types.RecentRootAddress)
	fmt.Printf("[EVIDENCE] 8272 canonical code length=%d keccak=%x\n", len(rr), crypto.Keccak256(rr))
	l.include("eip8272-recent-root-reference", frameTx("f1", nil, l.nonce(addrOf("f1")), []types.Frame{
		selfVerify(50_000, 100_000),
		{Mode: types.FrameModeVerify, Target: &[]common.Address{types.RecentRootAddress}[0], Limits: types.FrameGasLimits{Execution: 100_000}, Value: new(uint256.Int), Data: make([]byte, 72)},
	}, 1_000_000, 1_000_000))

	// 8. Statically invalid frame transaction: no frames.
	l.expectReject("eip8141-empty-frames", frameTx("f1", nil, l.nonce(addrOf("f1")), nil, 1_000_000, 1_000_000))

	fmt.Println("done")
}

// legacyCmd re-encodes a frame transaction into the pre-EIP-8250 wire layout
// ([chain_id, nonce, sender, frames, signatures, fees, blob_hashes]) without
// re-signing. The signature becomes invalid; the point is to probe whether a
// peer decodes that layout at all.
func legacyCmd(args []string) {
	fs := flag.NewFlagSet("legacy", flag.ExitOnError)
	in := fs.String("in", "", "raw frame transaction hex")
	fs.Parse(args)
	raw, err := hex.DecodeString(strings.TrimPrefix(*in, "0x"))
	if err != nil {
		panic(err)
	}
	var tx types.Transaction
	if err := tx.UnmarshalBinary(raw); err != nil {
		panic(err)
	}
	ft := tx.FrameTxData()
	legacy := struct {
		ChainID    *uint256.Int
		Nonce      uint64
		Sender     common.Address
		Frames     []types.Frame
		Signatures []types.FrameSignature
		Fees       types.FrameFees
		BlobHashes []common.Hash
	}{ft.ChainID, ft.NonceSeq, ft.Sender, ft.Frames, ft.Signatures, ft.Fees, ft.BlobHashes}
	body, err := rlp.EncodeToBytes(&legacy)
	if err != nil {
		panic(err)
	}
	fmt.Printf("0x%02x%x\n", types.FrameTxType, body)
}

// controlCmd prints a signed EIP-1559 transfer for the lab chain. Peers that
// decode it fine but reject the frame transaction isolate the failure to the
// frame type rather than to raw-transaction decoding in general.
func controlCmd(args []string) {
	fs := flag.NewFlagSet("control", flag.ExitOnError)
	key := fs.String("key", "f1", "lab key name")
	nonce := fs.Uint64("nonce", 0, "sender nonce")
	chain := fs.Uint64("chain", 51, "chain id")
	to := fs.String("to", "0x703c4b2bD9F3bA3F5E0F1b0d3A21cA0cBB9B46C7", "recipient")
	legacy := fs.Bool("legacy", false, "emit a pre-EIP-1559 transfer")
	unprotected := fs.Bool("unprotected", false, "sign without EIP-155 replay protection")
	fs.Parse(args)
	dst := common.HexToAddress(*to)
	var inner types.TxData = &types.DynamicFeeTx{
		ChainID:   new(big.Int).SetUint64(*chain),
		Nonce:     *nonce,
		GasTipCap: big.NewInt(1_000_000_000),
		GasFeeCap: big.NewInt(1_000_000_000),
		Gas:       21_000,
		To:        &dst,
		Value:     new(big.Int),
	}
	if *legacy {
		inner = &types.LegacyTx{
			Nonce:    *nonce,
			GasPrice: big.NewInt(1_000_000_000),
			Gas:      21_000,
			To:       &dst,
			Value:    new(big.Int),
		}
	}
	tx := types.NewTx(inner)
	var signer types.Signer = types.LatestSignerForChainID(new(big.Int).SetUint64(*chain))
	if *unprotected {
		signer = types.HomesteadSigner{}
	}
	signed, err := types.SignTx(tx, signer, ecdsaKey(*key))
	if err != nil {
		panic(err)
	}
	raw, err := signed.MarshalBinary()
	if err != nil {
		panic(err)
	}
	fmt.Printf("0x%x\n", raw)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: hegota-lab gen|test|legacy|control")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "gen":
		genCmd(os.Args[2:])
	case "test":
		testCmd(os.Args[2:])
	case "legacy":
		legacyCmd(os.Args[2:])
	case "control":
		controlCmd(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, "unknown subcommand", strings.Join(os.Args, " "))
		os.Exit(2)
	}
}
