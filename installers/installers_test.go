package installers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The synced files must stay byte-identical to what UPSTREAM.json records;
// a hand edit or a CRLF checkout would change what servers run.
func TestSyncedFilesMatchUpstream(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "UPSTREAM.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Commit string
		Files  []struct{ Path, SHA256 string }
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(m.Commit) || len(m.Files) == 0 {
		t.Fatalf("UPSTREAM.json is incomplete: %s", raw)
	}
	recorded := map[string]string{}
	for _, f := range m.Files {
		data, err := os.ReadFile(filepath.Join("..", filepath.FromSlash(f.Path)))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != f.SHA256 {
			t.Errorf("%s differs from the synced copy; resync instead of editing it", f.Path)
		}
		recorded[f.Path] = f.SHA256
	}
	if NodeScript().SHA256 != recorded["installers/node/msboost.sh"] {
		t.Error("embedded installer is not the synced one")
	}
	if ReinstallScript().SHA256 != recorded["installers/reinstall/reinstall.sh"] {
		t.Error("embedded reinstall script is not the synced one")
	}
}

// The reinstall script runs only if its bytes match the digest the manifest
// records; the unmodified upstream copy matches the source digest.
func TestReinstallScriptMatchesItsManifest(t *testing.T) {
	m := readReinstallManifest()
	a := ReinstallScript()
	sum := sha256.Sum256(a.Data)
	if len(a.Data) == 0 || hex.EncodeToString(sum[:]) != m.ExecutionSHA256 || a.SHA256 != m.ExecutionSHA256 {
		t.Fatal("reinstall.sh does not match executionSHA256")
	}
	upstream, err := os.ReadFile(filepath.Join("reinstall", "reinstall.upstream.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(upstream); hex.EncodeToString(sum[:]) != m.SourceSHA256 {
		t.Fatal("reinstall.upstream.sh does not match sourceSHA256")
	}
	if m.Repository != "https://github.com/bin456789/reinstall" || !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(ReinstallCommit()) {
		t.Fatalf("manifest %+v", m)
	}
}

func TestVersions(t *testing.T) {
	version := regexp.MustCompile(`^v\d+\.\d+\.\d+$`)
	if !version.MatchString(EngineVersion()) || !version.MatchString(GostVersion()) {
		t.Fatalf("engine %q, GOST %q", EngineVersion(), GostVersion())
	}
}

func TestEngineHasGostPins(t *testing.T) {
	e := NewEngine()
	url := regexp.MustCompile(`^https://github\.com/go-gost/gost/releases/download/v`)
	sum := regexp.MustCompile(`^[0-9a-f]{64}$`)
	if !url.MatchString(e.GostAMD64URL) || !url.MatchString(e.GostARM64URL) || !sum.MatchString(e.GostAMD64SHA256) || !sum.MatchString(e.GostARM64SHA256) {
		t.Fatalf("GOST pins missing: %+v", e)
	}
	// Without the binary digests a relay never reuses the server's copy.
	if !sum.MatchString(e.GostAMD64BinSHA256) || !sum.MatchString(e.GostARM64BinSHA256) {
		t.Fatalf("GOST binary digests missing: %+v", e)
	}
	if e.GostCache != nil {
		t.Fatal("this program must not push GOST over SSH")
	}
}

// The unmodified upstream copy and historical comments mention --insecure.
// Only the executable lines in the embedded DD installer are relevant here.
func TestReinstallDownloadsVerifyTLS(t *testing.T) {
	unsafeFlag := regexp.MustCompile(`(^|[[:space:]])(--insecure|-k|--no-check-certificate)([[:space:]]|$)`)
	for i, line := range strings.Split(string(ReinstallScript().Data), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && unsafeFlag.MatchString(line) {
			t.Errorf("TLS verification disabled on installer line %d", i+1)
		}
	}
}
