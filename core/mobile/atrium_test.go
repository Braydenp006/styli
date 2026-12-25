package mobile

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"styli/core/internal/devicekey"
	"styli/core/internal/pairing"
	"styli/core/internal/syncdev"
	"styli/core/internal/syncsrv"
	"styli/core/internal/vault"
)

type testKeeper struct {
	mu   sync.Mutex
	open map[string]bool
}

func (k *testKeeper) Free(dir string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return !k.open[dir]
}
func (k *testKeeper) Hold(dir string) bool   { return k.Free(dir) }
func (k *testKeeper) Release(string, string) {}

// Step 2 & Step 8 (docs/ANDROID-ATRIUM.md): a tablet running in atrium mode
// shares one Vault (with its Keeper), pairs another device natively, holds back
// a push to a notebook the tablet has open while syncing other notes, and
// accepts the push once the notebook closes (even across an atrium restart).
func TestAtriumModeSingleVaultPairingAndKeeper(t *testing.T) {
	oldSettle := vault.Settle
	vault.Settle = 0
	t.Cleanup(func() { vault.Settle = oldSettle })

	atriumVault := t.TempDir()
	atriumCfg := t.TempDir()
	atriumCache := t.TempDir()
	keeper := &testKeeper{open: map[string]bool{}}

	c, err := Open(atriumVault, atriumCfg, "My Tablet", nil, keeper)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer c.Close()

	if err := c.SetAtriumMode(true); err != nil {
		t.Fatalf("SetAtriumMode: %v", err)
	}
	if !c.IsAtrium() {
		t.Fatal("expected IsAtrium() == true")
	}
	if err := c.StartAtrium(atriumCache, "127.0.0.1:0"); err != nil {
		t.Fatalf("StartAtrium: %v", err)
	}
	port := c.AtriumPort()
	if port == 0 {
		t.Fatal("expected non-zero AtriumPort")
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)

	// Open pairing on the tablet atrium and pair a laptop device against it.
	openJSON, err := c.AtriumOpenPairing()
	if err != nil {
		t.Fatalf("AtriumOpenPairing: %v", err)
	}
	var st struct {
		Phase string `json:"phase"`
		Words string `json:"words"`
	}
	if err := json.Unmarshal([]byte(openJSON), &st); err != nil || st.Words == "" {
		t.Fatalf("open status: %s err=%v", openJSON, err)
	}

	laptopCfg := t.TempDir()
	laptopKey, err := devicekey.Load(laptopCfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	gotID, err := pairing.Join(ctx, addr, laptopKey, st.Words, "Laptop", func([]pairing.Symbol) bool {
		_, aerr := c.AtriumApprovePairing(true)
		return aerr == nil
	})
	if err != nil || gotID != c.AtriumKeyID() {
		t.Fatalf("pairing.Join: id=%q want=%q err=%v", gotID, c.AtriumKeyID(), err)
	}

	// Paired device appears in AtriumDevicesJSON.
	if devs := c.AtriumDevicesJSON(); !strings.Contains(devs, "Laptop") {
		t.Fatalf("AtriumDevicesJSON missing Laptop: %s", devs)
	}

	// Laptop syncs a normal note and a notebook while the notebook is held open on the tablet.
	laptopVaultDir := t.TempDir()
	lv, err := vault.Open(laptopVaultDir)
	if err != nil {
		t.Fatal(err)
	}
	lv.SetNotebooks(true)
	eng := syncdev.New(lv, nil, syncsrv.ClientTLS(laptopKey, c.AtriumKeyID()), addr, nil)

	// The atrium shares the tablet's settings: a change made on the tablet while it runs is what devices read.
	h := c.set.Hub()
	h.History.WindowMinutes = 47
	if err := c.set.SetHub(h); err != nil {
		t.Fatal(err)
	}
	if got, err := eng.AtriumSettings(ctx); err != nil || !strings.Contains(string(got), `"window_minutes":47`) {
		t.Fatalf("atrium settings after a change on the tablet: %s err=%v", got, err)
	}

	// Create a notebook on the atrium first, sync it to the laptop, then hold it open on the tablet.
	nbDir := "Sketch.ink"
	nbPath := filepath.Join(atriumVault, nbDir)
	if err := os.MkdirAll(nbPath, 0o755); err != nil {
		t.Fatal(err)
	}
	v1 := strings.Repeat("page-v1-stroke-data-", 2)
	v2 := strings.Repeat("page-v2-laptop-data-", 2)
	if err := os.WriteFile(filepath.Join(nbPath, "page-001.stylog"), []byte(v1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.v.Rescan(); err != nil {
		t.Fatal(err)
	}
	if err := eng.Sync(ctx); err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	if _, err := os.Stat(filepath.Join(laptopVaultDir, nbDir, "page-001.stylog")); err != nil {
		gs, _ := c.v.List()
		t.Fatalf("after initial sync: atrium groups=%+v, eng status=%+v, err=%v", gs, eng.Status(), err)
	}

	// Hold the notebook open on the tablet; laptop edits both the notebook and a new markdown note.
	keeper.mu.Lock()
	keeper.open[nbDir] = true
	keeper.mu.Unlock()
	if err := os.WriteFile(filepath.Join(laptopVaultDir, nbDir, "page-001.stylog"), []byte(v2), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := lv.CreateNote("hello.md", []byte("from laptop\n")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lv.Rescan(); err != nil {
		t.Fatal(err)
	}
	if err := eng.Sync(ctx); err != nil {
		t.Fatalf("sync while open: %v", err)
	}
	// hello.md synced, while Sketch.ink stayed at v1 because it is held open.
	if got, err := os.ReadFile(filepath.Join(atriumVault, "hello.md")); err != nil || string(got) != "from laptop\n" {
		t.Fatalf("hello.md on atrium: %q err=%v", got, err)
	}
	if got, _ := os.ReadFile(filepath.Join(nbPath, "page-001.stylog")); string(got) != v1 {
		t.Fatalf("open notebook was modified: %q", got)
	}

	// Release the notebook, restart the atrium (simulating service restart), and sync again.
	keeper.mu.Lock()
	keeper.open[nbDir] = false
	keeper.mu.Unlock()
	c.StopAtrium()
	if err := c.StartAtrium(atriumCache, "127.0.0.1:0"); err != nil {
		t.Fatalf("restart StartAtrium: %v", err)
	}
	addr2 := fmt.Sprintf("127.0.0.1:%d", c.AtriumPort())
	eng2 := syncdev.New(lv, nil, syncsrv.ClientTLS(laptopKey, c.AtriumKeyID()), addr2, nil)
	if err := eng2.Sync(ctx); err != nil {
		t.Fatalf("sync after release & restart: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(nbPath, "page-001.stylog")); string(got) != v2 {
		t.Fatalf("notebook did not update after release: %q", got)
	}
}

// Step 8 (docs/ANDROID-ATRIUM.md): case-colliding notes on a tablet atrium are
// renamed automatically on start (never dropped), and a stray temp file from a
// killed mid-write does not corrupt the vault or block restart.
func TestAtriumModeCaseTwinsAndMidWriteCrash(t *testing.T) {
	oldSettle := vault.Settle
	vault.Settle = 0
	t.Cleanup(func() { vault.Settle = oldSettle })

	atriumVault := t.TempDir()
	atriumCfg := t.TempDir()
	atriumCache := t.TempDir()

	// Create two files differing only in case, plus a stray temp file from an aborted write.
	if err := os.WriteFile(filepath.Join(atriumVault, "Notes.md"), []byte("upper\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(atriumVault, "notes.md")); err == nil {
		t.Skip("this disk cannot hold names that differ only in case")
	}
	if err := os.WriteFile(filepath.Join(atriumVault, "notes.md"), []byte("lower\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(atriumVault, ".styli-tmp-crashed"), []byte("partial"), 0o600); err != nil {
		t.Fatal(err)
	}

	c, err := Open(atriumVault, atriumCfg, "Tablet Atrium", nil, &testKeeper{open: map[string]bool{}})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer c.Close()
	if _, _, err := c.v.Rescan(); err != nil {
		t.Fatal(err)
	}

	if err := c.StartAtrium(atriumCache, "127.0.0.1:0"); err != nil {
		t.Fatalf("StartAtrium: %v", err)
	}

	// Both notes must survive with distinct case-insensitive names; temp file is ignored.
	groups, err := c.v.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("expected 2 surviving notes, got %d: %+v", len(groups), groups)
	}
	seenLower := map[string]bool{}
	for _, g := range groups {
		if g.Note == nil {
			t.Fatalf("unexpected non-note group: %+v", g)
		}
		lo := strings.ToLower(g.Note.Path)
		if seenLower[lo] {
			t.Fatalf("case twin still present: %s", g.Note.Path)
		}
		seenLower[lo] = true
	}

	// Kill and restart: both notes remain intact.
	c.StopAtrium()
	if err := c.StartAtrium(atriumCache, "127.0.0.1:0"); err != nil {
		t.Fatalf("restart StartAtrium: %v", err)
	}
	groups2, err := c.v.List()
	if err != nil || len(groups2) != 2 {
		t.Fatalf("after restart: %d err=%v", len(groups2), err)
	}
}
