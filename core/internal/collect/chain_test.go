package collect

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/mide-clp/longtail-platform/go/wallet"
)

func mintData(supply uint64, mintAuth, freeze bool) []byte {
	b := make([]byte, 82)
	if mintAuth {
		b[0] = 1
	}
	binary.LittleEndian.PutUint64(b[36:], supply)
	b[45] = 1
	if freeze {
		b[46] = 1
	}
	return b
}

func TestParseMint(t *testing.T) {
	m := parseMint(&account{Owner: tokenProgram, Data: mintData(1000, false, true)})
	if m == nil || m.MintAuthority || !m.Freeze || m.Supply != 1000 || m.Risky != 0 {
		t.Fatalf("mint = %+v", m)
	}
	// Token-2022 with a metadata pointer (18) and a permanent delegate (12)
	b := append(mintData(5, true, false), make([]byte, 84)...)
	b[165] = 1
	ext := func(typ, n int) {
		e := make([]byte, 4+n)
		binary.LittleEndian.PutUint16(e, uint16(typ))
		binary.LittleEndian.PutUint16(e[2:], uint16(n))
		b = append(b, e...)
	}
	ext(18, 64)
	ext(12, 32)
	m = parseMint(&account{Owner: token2022, Data: b})
	if m == nil || !m.MintAuthority || m.Risky != 1 {
		t.Fatalf("token-2022 mint = %+v", m)
	}
	if parseMint(&account{Owner: systemProgram, Data: b}) != nil || parseMint(nil) != nil {
		t.Error("an account that is not a mint was read as one")
	}
}

func TestHolderShares(t *testing.T) {
	held := []Held{{"curve", 800}, {"dev", 60}, {"w1", 50}, {"w1", 10}, {"w2", 30}}
	top, dev := HolderShares(held, func(o string) bool { return o != "curve" }, "dev", 1000)
	if math.Abs(top-0.15) > 1e-9 || math.Abs(dev-0.06) > 1e-9 {
		t.Errorf("top10 %v dev %v, want 0.15 and 0.06 (the pool is not a wallet)", top, dev)
	}
	if top, dev := HolderShares(held, func(string) bool { return true }, "", 0); top != 0 || dev != 0 {
		t.Error("no supply gives no share")
	}
}

// keyOf is a 32-byte key whose first byte is n.
func keyOf(n byte) []byte {
	b := make([]byte, 32)
	b[0] = n
	return b
}

func TestChainReadsEveryLaunch(t *testing.T) {
	d, _, _ := setup(t)
	ctx := context.Background()
	if err := d.MapLaunchpads(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Discover(ctx); err != nil {
		t.Fatal(err)
	}
	launches := count(t, d, `select count(*) from launches where born_at > $1`, d.now().Add(-chainWindow))
	if launches == 0 {
		t.Fatal("no launches to read")
	}
	creator, whale := wallet.Base58Encode(keyOf(7)), wallet.Base58Encode(keyOf(8))
	const pump = "6EF8rrecthR5Dkzon8Nwu78hRvfCKubJ14M5uBEwF6P"
	mints := map[string]bool{}
	pools := map[string]bool{}
	rows, _ := d.DB.Query(ctx, `select base_mint, first_pool from launches`)
	for rows.Next() {
		var m, p string
		_ = rows.Scan(&m, &p)
		mints[m], pools[p] = true, true
	}
	rows.Close()
	tokenAcc := func(owner []byte, amount uint64) []byte {
		b := make([]byte, 165)
		copy(b[32:], owner)
		binary.LittleEndian.PutUint64(b[64:], amount)
		return b
	}
	calls := map[string]int{}
	d.Chain = func() *wallet.Client {
		return wallet.NewCallerClient(func(_ context.Context, method string, params any, out any) error {
			calls[method]++
			ps := params.([]any)
			var res any
			switch method {
			case "getTokenLargestAccounts":
				res = map[string]any{"value": []map[string]string{{"address": "ta-curve"}, {"address": "ta-dev"}, {"address": "ta-whale"}}}
			case "getMultipleAccounts":
				var vals []any
				for _, a := range ps[0].([]string) {
					var owner string
					var data []byte
					switch {
					case mints[a]:
						owner, data = tokenProgram, mintData(1000, false, false)
					case pools[a]:
						owner, data = pump, make([]byte, 206)
						copy(data[49:], keyOf(7))
					case a == "ta-curve":
						owner, data = tokenProgram, tokenAcc(keyOf(9), 500)
					case a == "ta-dev":
						owner, data = tokenProgram, tokenAcc(keyOf(7), 200)
					case a == "ta-whale":
						owner, data = tokenProgram, tokenAcc(keyOf(8), 150)
					case a == wallet.Base58Encode(keyOf(9)):
						owner, data = pump, make([]byte, 206) // the curve: a program's account
					case a == creator || a == whale:
						owner, data = systemProgram, nil
					default:
						vals = append(vals, nil)
						continue
					}
					vals = append(vals, map[string]any{"owner": owner, "data": []string{base64.StdEncoding.EncodeToString(data), "base64"}})
				}
				res = map[string]any{"value": vals}
			}
			b, _ := json.Marshal(res)
			return json.Unmarshal(b, out)
		})
	}
	if err := d.ChainReads(ctx); err != nil {
		t.Fatalf("chain: %v", err)
	}
	if n := count(t, d, `select count(*) from launches where chain_read_at is not null and creator = $1`, creator); n != launches {
		t.Errorf("%d of %d launches read with their creator", n, launches)
	}
	if calls["getTokenLargestAccounts"] != launches {
		t.Errorf("largest accounts asked %d times for %d launches", calls["getTokenLargestAccounts"], launches)
	}
	for _, c := range []struct {
		id, outcome string
		value       float64
	}{{"mint_authority", "pass", -1}, {"freeze_authority", "pass", -1}, {"token_extensions", "pass", 0},
		// the curve's 500 are not a wallet's: the creator's 200 and the whale's 150 of 1,000
		{"top10_concentration", "fail", 0.35}, {"dev_held_share", "fail", 0.2}} {
		n := count(t, d, `select count(*) from birth_checks where check_id = $1 and outcome = $2 and source = 'rpc'`, c.id, c.outcome)
		var lo, hi *float64
		_ = d.DB.QueryRow(ctx, `select min(value)::float8, max(value)::float8 from birth_checks where check_id = $1`, c.id).Scan(&lo, &hi)
		if n != launches || (c.value >= 0 && (lo == nil || math.Abs(*lo-c.value) > 1e-9 || math.Abs(*hi-c.value) > 1e-9)) {
			t.Errorf("%s: %d of %d launches %s, want value %v", c.id, n, launches, c.outcome, c.value)
		}
	}
	// a second run has nothing left to read
	before := calls["getMultipleAccounts"]
	if err := d.ChainReads(ctx); err != nil || calls["getMultipleAccounts"] != before {
		t.Errorf("second run: %v, %d more calls", err, calls["getMultipleAccounts"]-before)
	}
}
