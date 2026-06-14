package blockchain

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string
// functions and the host wiring (mint, body, resolve), which need no network.
// The client's HTTP behaviour is covered in blockchain_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "blockchain" {
		t.Errorf("Scheme = %q, want blockchain", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "blockchain" {
		t.Errorf("Identity.Binary = %q, want blockchain", info.Identity.Binary)
	}
}

func TestClassifyTxHash(t *testing.T) {
	hash := "4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b"
	typ, id, err := Domain{}.Classify(hash)
	if err != nil {
		t.Fatalf("Classify tx: %v", err)
	}
	if typ != "tx" || id != hash {
		t.Errorf("Classify tx = (%q, %q), want (tx, %s)", typ, id, hash)
	}
}

func TestClassifyBitcoinAddress(t *testing.T) {
	cases := []struct {
		in  string
		typ string
	}{
		{"1A1zP1eP5QGefi2DMPTfTL5SLmv7Divfna", "address"},  // P2PKH
		{"3J98t1WpEZ73CNmQviecrnyiWrnqRhWNLy", "address"},  // P2SH
		{"bc1qar0srrr7xfkvy5l643lydnw9re59gtzzwf5mdq", "address"}, // bech32
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil {
			t.Fatalf("Classify %q: %v", tc.in, err)
		}
		if typ != tc.typ || id != tc.in {
			t.Errorf("Classify(%q) = (%q, %q), want (%q, %q)", tc.in, typ, id, tc.typ, tc.in)
		}
	}
}

func TestClassifyBlock(t *testing.T) {
	typ, id, err := Domain{}.Classify("latest")
	if err != nil {
		t.Fatalf("Classify block: %v", err)
	}
	if typ != "block" || id != "latest" {
		t.Errorf("Classify(latest) = (%q, %q), want (block, latest)", typ, id)
	}
}

func TestLocateAddress(t *testing.T) {
	got, err := Domain{}.Locate("address", "1A1zP1eP5QGefi2DMPTfTL5SLmv7Divfna")
	want := "https://www.blockchain.com/btc/address/1A1zP1eP5QGefi2DMPTfTL5SLmv7Divfna"
	if err != nil || got != want {
		t.Errorf("Locate address = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateTx(t *testing.T) {
	hash := "4a5e1e4baab89f3a32518a88c31bc87f618f76673e2cc77ab2127b7afdeda33b"
	got, err := Domain{}.Locate("tx", hash)
	want := "https://www.blockchain.com/btc/tx/" + hash
	if err != nil || got != want {
		t.Errorf("Locate tx = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateBlock(t *testing.T) {
	got, err := Domain{}.Locate("block", "953651")
	want := "https://www.blockchain.com/btc/block/953651"
	if err != nil || got != want {
		t.Errorf("Locate block = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "x")
	if err == nil {
		t.Error("expected error for unknown URI type")
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	addr := &Address{
		Address:       "1A1zP1eP5QGefi2DMPTfTL5SLmv7Divfna",
		TxCount:       1,
		TotalReceived: 5000000000,
	}
	u, err := h.Mint(addr)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	if want := "blockchain://address/1A1zP1eP5QGefi2DMPTfTL5SLmv7Divfna"; u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}
}
