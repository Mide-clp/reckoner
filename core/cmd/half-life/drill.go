package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"github.com/mide-clp/longtail-platform/go/wallet"
	"github.com/mide-clp/longtail-platform/go/wallet/hotkey"

	"github.com/mide-clp/half-life/core/internal/app"
	"github.com/mide-clp/half-life/core/internal/links"
	"github.com/mide-clp/half-life/core/internal/proof"
)

// runMemoDrill proves the memo path on devnet: a key made in memory, a
// devnet airdrop, one memo sent and read back. It refuses any RPC whose
// genesis hash is not devnet's; the key is never written anywhere.
func runMemoDrill(ctx context.Context) error {
	url := env("HALFLIFE_DEVNET_RPC", "https://api.devnet.solana.com")
	rpc := wallet.NewClient(url, nil)
	cluster, err := genesisCluster(ctx, rpc)
	if err != nil {
		return err
	}
	if cluster != proof.Devnet {
		return fmt.Errorf("the drill runs on devnet only; this RPC serves %s", cluster)
	}
	key, err := hotkey.NewEphemeral()
	if err != nil {
		return err
	}
	me := key.PublicKey()
	log.Printf("drill: ephemeral devnet key %s", me)

	// before funding: the cluster must parse and verify the signed memo;
	// an unfunded payer can only fail on its missing account
	sum0 := sha256.Sum256([]byte("drill-precheck"))
	tx, _, err := (&proof.Publisher{RPC: rpc, Signer: key}).Build(ctx, fmt.Sprintf("%s:v1:drill:%s", app.Slug, hex.EncodeToString(sum0[:])))
	if err != nil {
		return err
	}
	sim, err := rpc.SimulateTransaction(ctx, tx.Serialize(), wallet.SimOptions{SigVerify: true, Commitment: wallet.Confirmed})
	if err != nil {
		return fmt.Errorf("devnet simulate: %w", err)
	}
	fmt.Printf("drill: devnet parsed the signed memo; unfunded simulation says %s\n", string(sim.Err))

	wait := 90 * time.Second
	var airdrop string
	if err := rpc.Call(ctx, "requestAirdrop", []any{me.String(), 10_000_000}, &airdrop); err != nil {
		// the public devnet RPC faucet is closed; a person funds the key
		// at faucet.solana.com while the drill waits
		wait = 15 * time.Minute
		if d, perr := time.ParseDuration(env("HALFLIFE_DRILL_WAIT", "")); perr == nil {
			wait = d
		}
		fmt.Printf("NEEDS OPERATOR: the devnet airdrop failed (%v). Send 0.01 devnet SOL to %s at https://faucet.solana.com within %s.\n", err, me, wait)
	}
	deadline := time.Now().Add(wait)
	for {
		bal, err := rpc.GetBalance(ctx, me)
		if err == nil && bal > 0 {
			log.Printf("drill: funded with %.3f devnet SOL", float64(bal)/wallet.LamportsPerSOL)
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the key was not funded within %s", wait)
		}
		time.Sleep(3 * time.Second)
	}

	sum := sha256.Sum256([]byte("drill " + time.Now().UTC().Format(time.RFC3339Nano)))
	memo := fmt.Sprintf("%s:v1:drill:%s", app.Slug, hex.EncodeToString(sum[:]))
	pub := &proof.Publisher{RPC: rpc, Signer: key}
	sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	landed, err := pub.Send(sctx, memo, func(sig string) { log.Printf("drill: sent %s", sig) })
	if err != nil {
		return err
	}
	var r *proof.Read
	for i := 0; i < 10; i++ {
		if r, err = proof.ReadMemo(ctx, rpc, landed.Signature); err == nil && r.Found {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		return err
	}
	if err := proof.Check(r, memo, me.String()); err != nil {
		return fmt.Errorf("read back: %w", err)
	}
	fmt.Printf("MEMO DRILL OK cluster=devnet slot=%d memo=%s\n%s\n", landed.Slot, memo, links.TxLink(landed.Signature, proof.Devnet))
	return nil
}
