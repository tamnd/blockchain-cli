// Package blockchain is the library behind the blockchain command line:
// the HTTP client, request shaping, and the typed data models for
// blockchain.info public endpoints.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries
// transient failures (429 and 5xx) that a public API can throw under load.
// Build your endpoint calls and JSON decoding on top of it.
package blockchain

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultUserAgent identifies the client to blockchain.info. A real, honest
// User-Agent is both polite and the thing most likely to keep you unblocked.
const DefaultUserAgent = "blockchain-cli/dev (+https://github.com/tamnd/blockchain-cli)"

// Host is the site this client talks to.
const Host = "blockchain.info"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Config holds tuneable knobs a host or the CLI can override.
type Config struct {
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		UserAgent: DefaultUserAgent,
		Rate:      500 * time.Millisecond,
		Retries:   5,
		Timeout:   30 * time.Second,
	}
}

// Client talks to blockchain.info over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		HTTP:      &http.Client{Timeout: cfg.Timeout},
		UserAgent: cfg.UserAgent,
		Rate:      cfg.Rate,
		Retries:   cfg.Retries,
	}
}

// get fetches url and returns the response body. It paces and retries
// according to the client's settings. The caller owns nothing extra; the body
// is read fully and closed here.
func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// --- output types ---

// Price is the BTC price in one currency from /ticker.
type Price struct {
	Currency string  `kit:"id" json:"currency"`
	Last     float64 `json:"last"`
	Buy      float64 `json:"buy"`
	Sell     float64 `json:"sell"`
	Symbol   string  `json:"symbol"`
}

// Stats is the Bitcoin network snapshot from /stats.
type Stats struct {
	Difficulty           float64 `kit:"id" json:"difficulty"`
	HashRate             float64 `json:"hash_rate"`
	TotalBitcoins        float64 `json:"total_bitcoins"`
	MarketPriceUSD       float64 `json:"market_price_usd"`
	TradeVolumeBTC       float64 `json:"trade_volume_btc"`
	MinutesBetweenBlocks float64 `json:"minutes_between_blocks"`
	BlockHeight          int     `json:"block_height"`
}

// Block is the latest block summary from /latestblock.
type Block struct {
	Hash       string `kit:"id" json:"hash"`
	Height     int    `json:"height"`
	Time       int64  `json:"time"`
	BlockIndex int    `json:"block_index"`
	TxCount    int    `json:"tx_count"`
}

// Address is address info from /rawaddr/<address>.
type Address struct {
	Address       string `kit:"id" json:"address"`
	TxCount       int    `json:"tx_count"`
	TotalReceived int64  `json:"total_received"`
	TotalSent     int64  `json:"total_sent"`
	FinalBalance  int64  `json:"final_balance"`
}

// Transaction is a raw transaction from /rawtx/<hash>.
type Transaction struct {
	Hash        string `kit:"id" json:"hash"`
	Time        int64  `json:"time"`
	BlockHeight int    `json:"block_height"`
	Fee         int64  `json:"fee"`
	InputCount  int    `json:"input_count"`
	OutputCount int    `json:"output_count"`
	InputSum    int64  `json:"input_sum"`
	OutputSum   int64  `json:"output_sum"`
}

// --- wire shapes ---

type tickerEntry struct {
	Last   float64 `json:"last"`
	Buy    float64 `json:"buy"`
	Sell   float64 `json:"sell"`
	Symbol string  `json:"symbol"`
}

type statsWire struct {
	Difficulty           float64 `json:"difficulty"`
	HashRate             float64 `json:"hash_rate"`
	TotalBC              float64 `json:"total_bc"`
	MarketPriceUSD       float64 `json:"market_price_usd"`
	TradeVolumeBTC       float64 `json:"trade_volume_btc"`
	MinutesBetweenBlocks float64 `json:"minutes_between_blocks"`
	NBlocksTotal         int     `json:"n_blocks_total"`
}

type latestBlockWire struct {
	Hash       string  `json:"hash"`
	Time       int64   `json:"time"`
	BlockIndex int     `json:"block_index"`
	Height     int     `json:"height"`
	TxIndexes  []int64 `json:"txIndexes"`
}

type rawAddrWire struct {
	Address       string `json:"address"`
	NTx           int    `json:"n_tx"`
	TotalReceived int64  `json:"total_received"`
	TotalSent     int64  `json:"total_sent"`
	FinalBalance  int64  `json:"final_balance"`
}

type prevOutWire struct {
	Value int64 `json:"value"`
}

type txInputWire struct {
	PrevOut prevOutWire `json:"prev_out"`
}

type txOutputWire struct {
	Value int64 `json:"value"`
}

type rawTxWire struct {
	Hash        string         `json:"hash"`
	Time        int64          `json:"time"`
	BlockHeight int            `json:"block_height"`
	Fee         int64          `json:"fee"`
	Inputs      []txInputWire  `json:"inputs"`
	Out         []txOutputWire `json:"out"`
}

// --- API methods ---

// GetTicker fetches /ticker and returns prices for all currencies. If currency
// is non-empty, only that currency is returned.
func (c *Client) GetTicker(ctx context.Context, currency string) ([]*Price, error) {
	body, err := c.get(ctx, BaseURL+"/ticker")
	if err != nil {
		return nil, err
	}
	var raw map[string]tickerEntry
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode ticker: %w", err)
	}
	var out []*Price
	for cur, e := range raw {
		if currency != "" && cur != currency {
			continue
		}
		out = append(out, &Price{
			Currency: cur,
			Last:     e.Last,
			Buy:      e.Buy,
			Sell:     e.Sell,
			Symbol:   e.Symbol,
		})
	}
	return out, nil
}

// GetStats fetches /stats and /latestblock, combines them into one Stats record.
func (c *Client) GetStats(ctx context.Context) (*Stats, error) {
	body, err := c.get(ctx, BaseURL+"/stats?format=json")
	if err != nil {
		return nil, err
	}
	var sw statsWire
	if err := json.Unmarshal(body, &sw); err != nil {
		return nil, fmt.Errorf("decode stats: %w", err)
	}

	lb, err := c.getLatestBlock(ctx)
	if err != nil {
		return nil, err
	}

	return &Stats{
		Difficulty:           sw.Difficulty,
		HashRate:             sw.HashRate,
		TotalBitcoins:        sw.TotalBC,
		MarketPriceUSD:       sw.MarketPriceUSD,
		TradeVolumeBTC:       sw.TradeVolumeBTC,
		MinutesBetweenBlocks: sw.MinutesBetweenBlocks,
		BlockHeight:          lb.Height,
	}, nil
}

// GetLatestBlock fetches /latestblock and returns the latest block.
func (c *Client) GetLatestBlock(ctx context.Context) (*Block, error) {
	lb, err := c.getLatestBlock(ctx)
	if err != nil {
		return nil, err
	}
	return &Block{
		Hash:       lb.Hash,
		Height:     lb.Height,
		Time:       lb.Time,
		BlockIndex: lb.BlockIndex,
		TxCount:    len(lb.TxIndexes),
	}, nil
}

func (c *Client) getLatestBlock(ctx context.Context) (*latestBlockWire, error) {
	body, err := c.get(ctx, BaseURL+"/latestblock")
	if err != nil {
		return nil, err
	}
	var lb latestBlockWire
	if err := json.Unmarshal(body, &lb); err != nil {
		return nil, fmt.Errorf("decode latestblock: %w", err)
	}
	return &lb, nil
}

// GetAddress fetches /rawaddr/<address>?limit=<limit>.
func (c *Client) GetAddress(ctx context.Context, address string, limit int) (*Address, error) {
	url := fmt.Sprintf("%s/rawaddr/%s?limit=%d", BaseURL, address, limit)
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw rawAddrWire
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode rawaddr: %w", err)
	}
	return &Address{
		Address:       raw.Address,
		TxCount:       raw.NTx,
		TotalReceived: raw.TotalReceived,
		TotalSent:     raw.TotalSent,
		FinalBalance:  raw.FinalBalance,
	}, nil
}

// GetTransaction fetches /rawtx/<hash> and computes input/output sums.
func (c *Client) GetTransaction(ctx context.Context, hash string) (*Transaction, error) {
	url := fmt.Sprintf("%s/rawtx/%s", BaseURL, hash)
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}
	var raw rawTxWire
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode rawtx: %w", err)
	}

	var inSum int64
	for _, inp := range raw.Inputs {
		inSum += inp.PrevOut.Value
	}
	var outSum int64
	for _, o := range raw.Out {
		outSum += o.Value
	}

	return &Transaction{
		Hash:        raw.Hash,
		Time:        raw.Time,
		BlockHeight: raw.BlockHeight,
		Fee:         raw.Fee,
		InputCount:  len(raw.Inputs),
		OutputCount: len(raw.Out),
		InputSum:    inSum,
		OutputSum:   outSum,
	}, nil
}
