package blockchain

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes blockchain as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/blockchain-cli/blockchain"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then
// dereferences blockchain:// URIs by routing to the operations Register
// installs. The same Domain also builds the standalone blockchain binary (see
// cli.NewApp), so the binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the blockchain driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "blockchain",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "blockchain",
			Short:  "A command line for blockchain.info.",
			Long: `A command line for blockchain.info.

blockchain reads public Bitcoin blockchain data over plain HTTPS, shapes it
into clean records, and prints output that pipes into the rest of your tools.
No API key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/blockchain-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name: "price", Group: "read", Single: true,
		Summary: "BTC price in all currencies (or one with --currency)",
		URIType: "price",
	}, handlePrice)

	kit.Handle(app, kit.OpMeta{
		Name: "stats", Group: "read", Single: true,
		Summary: "Bitcoin network statistics",
		URIType: "stats",
	}, handleStats)

	kit.Handle(app, kit.OpMeta{
		Name: "block", Group: "read", Single: true,
		Summary: "Latest block info",
		URIType: "block",
	}, handleBlock)

	kit.Handle(app, kit.OpMeta{
		Name: "address", Group: "read", Single: true,
		Summary:  "Address balance and transaction count",
		URIType:  "address",
		Resolver: true,
		Args:     []kit.Arg{{Name: "address", Help: "Bitcoin address"}},
	}, handleAddress)

	kit.Handle(app, kit.OpMeta{
		Name: "tx", Group: "read", Single: true,
		Summary:  "Raw transaction details",
		URIType:  "tx",
		Resolver: true,
		Args:     []kit.Arg{{Name: "hash", Help: "transaction hash"}},
	}, handleTx)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type priceInput struct {
	Currency string  `kit:"flag" help:"filter to specific currency (USD, EUR, etc.)"`
	Client   *Client `kit:"inject"`
}

type statsInput struct {
	Client *Client `kit:"inject"`
}

type blockInput struct {
	Client *Client `kit:"inject"`
}

type addressInput struct {
	Address string  `kit:"arg" help:"Bitcoin address"`
	Limit   int     `kit:"flag,inherit" help:"max transactions" default:"5"`
	Client  *Client `kit:"inject"`
}

type txInput struct {
	Hash   string  `kit:"arg" help:"transaction hash"`
	Client *Client `kit:"inject"`
}

// --- handlers ---

func handlePrice(ctx context.Context, in priceInput, emit func(*Price) error) error {
	prices, err := in.Client.GetTicker(ctx, in.Currency)
	if err != nil {
		return mapErr(err)
	}
	for _, p := range prices {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

func handleStats(ctx context.Context, in statsInput, emit func(*Stats) error) error {
	s, err := in.Client.GetStats(ctx)
	if err != nil {
		return mapErr(err)
	}
	return emit(s)
}

func handleBlock(ctx context.Context, in blockInput, emit func(*Block) error) error {
	b, err := in.Client.GetLatestBlock(ctx)
	if err != nil {
		return mapErr(err)
	}
	return emit(b)
}

func handleAddress(ctx context.Context, in addressInput, emit func(*Address) error) error {
	limit := in.Limit
	if limit <= 0 {
		limit = 5
	}
	a, err := in.Client.GetAddress(ctx, in.Address, limit)
	if err != nil {
		return mapErr(err)
	}
	return emit(a)
}

func handleTx(ctx context.Context, in txInput, emit func(*Transaction) error) error {
	tx, err := in.Client.GetTransaction(ctx, in.Hash)
	if err != nil {
		return mapErr(err)
	}
	return emit(tx)
}

// --- Resolver: pure string functions, no network ---

// Classify turns any accepted input into the canonical (type, id).
// Bitcoin address starts with 1, 3, or bc1; 64-char hex is a tx hash.
func (Domain) Classify(input string) (uriType, id string, err error) {
	input = strings.TrimSpace(input)
	if len(input) == 64 && isHex(input) {
		return "tx", input, nil
	}
	if isBitcoinAddress(input) {
		return "address", input, nil
	}
	return "block", input, nil
}

// Locate returns the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "address":
		return "https://www.blockchain.com/btc/address/" + id, nil
	case "tx":
		return "https://www.blockchain.com/btc/tx/" + id, nil
	case "block":
		return "https://www.blockchain.com/btc/block/" + id, nil
	default:
		return "", errs.Usage("blockchain has no resource type %q", uriType)
	}
}

// --- helpers ---

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func isBitcoinAddress(s string) bool {
	if len(s) < 25 || len(s) > 62 {
		return false
	}
	// Legacy (P2PKH / P2SH): starts with 1 or 3
	if s[0] == '1' || s[0] == '3' {
		return true
	}
	// Bech32 (SegWit): starts with bc1
	if strings.HasPrefix(s, "bc1") {
		return true
	}
	return false
}

func mapErr(err error) error {
	return err
}
