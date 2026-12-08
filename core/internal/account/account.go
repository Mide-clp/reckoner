// Package account is sign-in with a Solana wallet. The wallet signs a plain
// message with a nonce, and the server checks the ed25519 signature. The
// session cookie is HttpOnly and SameSite=Strict. Only its SHA-256 is stored.
// The package also deletes a wallet's data when the wallet asks.
package account

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/wallet"

	"github.com/mide-clp/half-life/core/internal/app"
)

// Settings.
const (
	Cookie     = "hl_session"
	NonceTTL   = 5 * time.Minute
	SessionTTL = 30 * 24 * time.Hour
)

// Errors a sign-in can fail with; each reads as a sentence.
var (
	ErrMessage   = errors.New("the signed message is not the one " + app.Name + " asked for")
	ErrNonce     = errors.New("the sign-in request has expired or was already used; start again")
	ErrSignature = errors.New("the signature does not match the wallet")
)

// Store keeps nonces and sessions.
type Store struct {
	DB  *pgxpool.Pool
	Now func() time.Time
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Challenge is what the wallet is asked to sign.
type Challenge struct {
	Nonce   string    `json:"nonce"`
	Message string    `json:"message"`
	Expires time.Time `json:"expires_at"`
}

// Message is the text a wallet signs. It names the site, the address and
// says plainly that it is not a transaction.
func Message(domain, address, nonce string, issued, expires time.Time) string {
	return fmt.Sprintf("%s wants you to sign in with your Solana wallet:\n%s\n\n"+
		"Sign in to see what is yours on %s. This is not a transaction and costs nothing.\n\n"+
		"Domain: %s\nNonce: %s\nIssued At: %s\nExpiration Time: %s",
		domain, address, app.Name, domain, nonce, issued.UTC().Format(time.RFC3339), expires.UTC().Format(time.RFC3339))
}

// Begin makes a single-use nonce and the message for address.
func (s *Store) Begin(ctx context.Context, domain, address string) (*Challenge, error) {
	if _, err := wallet.ParsePublicKey(address); err != nil {
		return nil, fmt.Errorf("that is not a Solana address")
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	nonce := hex.EncodeToString(b)
	now := s.now()
	exp := now.Add(NonceTTL)
	if _, err := s.DB.Exec(ctx, `insert into auth_nonces (nonce, created_at, expires_at) values ($1, $2, $3)`, nonce, now, exp); err != nil {
		return nil, err
	}
	return &Challenge{Nonce: nonce, Message: Message(domain, address, nonce, now, exp), Expires: exp}, nil
}

// field reads "Name: value" from a message.
func field(msg, name string) string {
	for _, line := range strings.Split(msg, "\n") {
		if v, ok := strings.CutPrefix(line, name+": "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Finish checks a signed message and, when it holds, opens a session and
// answers its token (for the cookie; only its hash is stored).
func (s *Store) Finish(ctx context.Context, domain, address, msg string, sig []byte) (string, error) {
	pk, err := wallet.ParsePublicKey(address)
	if err != nil {
		return "", ErrMessage
	}
	nonce := field(msg, "Nonce")
	issued, err1 := time.Parse(time.RFC3339, field(msg, "Issued At"))
	exp, err2 := time.Parse(time.RFC3339, field(msg, "Expiration Time"))
	if nonce == "" || err1 != nil || err2 != nil || msg != Message(domain, address, nonce, issued, exp) {
		return "", ErrMessage
	}
	if len(sig) != ed25519.SignatureSize || !ed25519.Verify(ed25519.PublicKey(pk[:]), []byte(msg), sig) {
		return "", ErrSignature
	}
	now := s.now()
	// the nonce is spent whether or not what follows succeeds
	tag, err := s.DB.Exec(ctx, `update auth_nonces set used_at = $2 where nonce = $1 and used_at is null and expires_at > $2`, nonce, now)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 || now.After(exp) {
		return "", ErrNonce
	}
	tok := make([]byte, 32)
	if _, err := rand.Read(tok); err != nil {
		return "", err
	}
	token := hex.EncodeToString(tok)
	if _, err := s.DB.Exec(ctx, `insert into wallet_sessions (token_hash, wallet, created_at, expires_at, last_seen) values ($1, $2, $3, $4, $3)`,
		Hash(token), address, now, now.Add(SessionTTL)); err != nil {
		return "", err
	}
	return token, nil
}

// Hash is the stored form of a session token.
func Hash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// Wallet is the signed-in wallet of r, or "".
func (s *Store) Wallet(r *http.Request) string {
	c, err := r.Cookie(Cookie)
	if err != nil || c.Value == "" {
		return ""
	}
	var w string
	err = s.DB.QueryRow(r.Context(), `update wallet_sessions set last_seen = $2 where token_hash = $1 and expires_at > $2 returning wallet`,
		Hash(c.Value), s.now()).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) || err != nil {
		return ""
	}
	return w
}

// SetCookie puts the session cookie on w.
func SetCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: Cookie, Value: token, Path: "/", MaxAge: maxAge, HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
}

// SignOut deletes r's session.
func (s *Store) SignOut(ctx context.Context, r *http.Request) error {
	c, err := r.Cookie(Cookie)
	if err != nil {
		return nil
	}
	_, err = s.DB.Exec(ctx, `delete from wallet_sessions where token_hash = $1`, Hash(c.Value))
	return err
}

// DeleteData removes everything Half-Life holds about wallet and stops
// collecting it: early buys, the buyer row, preferences, follows and
// sessions.
func (s *Store) DeleteData(ctx context.Context, wallet string) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for _, q := range []string{
		`delete from early_buys where wallet = $1`,
		`delete from buyers where wallet = $1`,
		`delete from wallet_prefs where wallet = $1`,
		`delete from follows where wallet = $1`,
		`delete from following where wallet = $1`,
		`delete from reader_visits where wallet = $1`,
		`delete from wallet_sessions where wallet = $1`,
		`delete from card_notes where wallet = $1`,
		`delete from followed_buys where wallet = $1`,
		`delete from followed_reads where wallet = $1`,
		// the wallets only this reader followed
		`delete from followed_buys b where not exists (select 1 from following f where f.kind = 'wallet' and f.target = b.wallet and f.wallet <> $1)`,
		`delete from followed_reads r where not exists (select 1 from following f where f.kind = 'wallet' and f.target = r.wallet and f.wallet <> $1)`,
	} {
		if _, err := tx.Exec(ctx, q, wallet); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `insert into do_not_collect (wallet, at) values ($1, $2) on conflict do nothing`, wallet, s.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DropUnfollowed deletes the buys and read times of wallets no reader
// follows any more.
func DropUnfollowed(ctx context.Context, db *pgxpool.Pool) error {
	if _, err := db.Exec(ctx, `delete from followed_buys b where not exists (select 1 from following f where f.kind = 'wallet' and f.target = b.wallet)`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `delete from followed_reads r where not exists (select 1 from following f where f.kind = 'wallet' and f.target = r.wallet)`)
	return err
}

// Retention deletes raw early buys older than keep, spent nonces and
// ended sessions. It answers the early buys deleted.
func (s *Store) Retention(ctx context.Context, keep time.Duration) (int64, error) {
	now := s.now()
	tag, err := s.DB.Exec(ctx, `delete from early_buys where at < $1`, now.Add(-keep))
	if err != nil {
		return 0, err
	}
	if _, err := s.DB.Exec(ctx, `delete from followed_buys where at < $1`, now.Add(-keep)); err != nil {
		return 0, err
	}
	if err := DropUnfollowed(ctx, s.DB); err != nil {
		return 0, err
	}
	if _, err := s.DB.Exec(ctx, `delete from auth_nonces where expires_at < $1`, now.Add(-time.Hour)); err != nil {
		return 0, err
	}
	if _, err := s.DB.Exec(ctx, `delete from wallet_sessions where expires_at < $1`, now); err != nil {
		return 0, err
	}
	// per-wallet allowance counters are kept two days
	if _, err := s.DB.Exec(ctx, `delete from api_calls where host like 'bags:%' and day < ($1::timestamptz at time zone 'utc')::date - 2`, now); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// BuysKeep is how long raw early buys (wallet addresses) are kept.
const BuysKeep = 45 * 24 * time.Hour
