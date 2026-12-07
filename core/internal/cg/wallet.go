package cg

import (
	"context"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"
)

// WrappedSOL is the mint a trade paid in SOL names.
const WrappedSOL = "So11111111111111111111111111111111111111112"

// NotBuys are mints whose receipt is a sale, not a buy: SOL and the two
// dollar tokens a trade is priced in.
var NotBuys = map[string]bool{
	WrappedSOL: true,
	"EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v": true, // USDC
	"Es9vMFrzaCERmJfrF4H2FYD4KCoNkY2Lv7VeG2Ys2vT8": true, // USDT
}

// WalletTrade is one trade by a wallet: the token it received and what it
// gave for it.
type WalletTrade struct {
	Pool    string
	Got     string   // mint received
	Gave    string   // mint given
	GaveAmt *float64 // amount given, in Gave's units
	USD     *float64
	At      time.Time
}

// WalletTradesMax is the most trades one read returns.
const WalletTradesMax = 100

// WalletTrades reads a wallet's latest Solana trades (one page of up to
// 100, Analyst plan). They are handed to the caller and never stored.
func (k *Caller) WalletTrades(ctx context.Context, wallet string) ([]WalletTrade, *clients.Resp, error) {
	var l *clients.CGWalletTrades
	p := *k
	p.private = true // the URL holds the wallet: never recorded
	r, err := p.do(ctx, "wallet trades", func(ctx context.Context) (r *clients.Resp, err error) {
		l, r, err = k.c.g().OnchainWalletTrades(ctx, sol, wallet, clients.CGWalletTradesOpts{PerPage: WalletTradesMax})
		return r, err
	})
	if err != nil {
		return nil, r, err
	}
	out := make([]WalletTrade, 0, len(l.Data))
	for _, d := range l.Data {
		a := d.Attributes
		t := parseTime(a.BlockTimestamp)
		if t == nil || a.ToTokenAddress == "" {
			continue
		}
		out = append(out, WalletTrade{Pool: a.PoolAddress, Got: a.ToTokenAddress, Gave: a.FromTokenAddress, GaveAmt: num(a.FromTokenAmount), USD: num(a.VolumeInUSD), At: *t})
	}
	return out, r, nil
}
