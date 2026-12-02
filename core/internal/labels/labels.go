// Package labels gives a launch its plain labels.
//
// Carried from crypto-research-harness core/internal/labels/labels.go (the
// fixed label list with Help, the CoinGecko category mapping CGCategory and
// the launchpad-mint test isLaunchpadMint), trimmed to labels a Solana
// launch can have.
package labels

import "strings"

// Label is one chip with its meaning and its glossary entry.
type Label struct {
	Label string `json:"label"`
	Help  string `json:"help"`
	Term  string `json:"term,omitempty"`
}

// The labels, in chip order.
const (
	Meme      = "Meme"
	AI        = "AI"
	DeFi      = "DeFi"
	Gaming    = "Gaming"
	DePIN     = "DePIN"
	Graduated = "Graduated"
	OnCurve   = "On its bonding curve"
	Listed    = "Listed on CoinGecko"
	NotListed = "Not listed"
)

// Help says what each label means.
var Help = map[string]string{
	Meme:      "A memecoin: its value is attention and community, not a product.",
	AI:        "Artificial intelligence or AI agents.",
	DeFi:      "Decentralised finance: trading, lending, yield.",
	Gaming:    "Games and gaming platforms.",
	DePIN:     "Networks of physical devices paid in tokens.",
	Graduated: "The token left its bonding curve for an open pool.",
	OnCurve:   "The token still trades on the launchpad's starter pricing.",
	Listed:    "CoinGecko has given the token its own coin page.",
	NotListed: "CoinGecko has not given the token a coin page.",
}

var terms = map[string]string{Graduated: "graduation", OnCurve: "bonding-curve", Listed: "listed", NotListed: "listed", Meme: "narrative"}

// sectorLabel maps a kept sector id to a label (the harness's CGCategory,
// cut to Solana sectors).
var sectorLabel = map[string]string{
	"solana-meme": Meme, "pumpfun-ecosystem": Meme, "ai-agents": AI, "defi": DeFi, "gaming": Gaming, "depin": DePIN,
}

// Input is what a launch's labels come from.
type Input struct {
	Sectors   []string
	Graduated bool
	Listed    bool
	Launchpad string // display name
	Mint      string
}

// Derive gives the labels in chip order, each once.
func Derive(in Input) []Label {
	seen := map[string]bool{}
	var out []Label
	add := func(l string) {
		if l == "" || seen[l] {
			return
		}
		seen[l] = true
		out = append(out, Label{Label: l, Help: Help[l], Term: terms[l]})
	}
	for _, s := range in.Sectors {
		add(sectorLabel[s])
	}
	if len(in.Sectors) == 0 && isLaunchpadMint(in.Mint) {
		add(Meme)
	}
	if in.Launchpad != "" && !seen[in.Launchpad] {
		seen[in.Launchpad] = true
		out = append(out, Label{Label: in.Launchpad, Help: "The launchpad the token was created on.", Term: "launchpad"})
	}
	if in.Graduated {
		add(Graduated)
	} else {
		add(OnCurve)
	}
	if in.Listed {
		add(Listed)
	} else {
		add(NotListed)
	}
	return out
}

// isLaunchpadMint: pump.fun and LetsBonk mints end in "pump" and "bonk".
func isLaunchpadMint(m string) bool {
	return strings.HasSuffix(m, "pump") || strings.HasSuffix(m, "bonk")
}
