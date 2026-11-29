// Package installers embeds what the executor sends to servers: the node
// installer, the pinned GOST archives for relays and the pinned reinstall
// script for DD. All are synced from the website repository (see
// UPSTREAM.json); never edit them here, run
// `go run ./scripts/syncnode -tag <tag>` instead.
package installers

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"regexp"

	"github.com/mozziexwz/node_local/internal/executor"
)

//go:embed node/msboost.sh
var nodeScript []byte

//go:embed gost.json
var gostJSON []byte

//go:embed reinstall/reinstall.sh
var reinstallScript []byte

//go:embed reinstall/manifest.json
var reinstallManifestJSON []byte

// NodeScript returns the node installer as the executor's deploy task takes it.
func NodeScript() executor.Asset {
	sum := sha256.Sum256(nodeScript)
	return executor.Asset{Data: nodeScript, SHA256: hex.EncodeToString(sum[:])}
}

type reinstallManifest struct {
	Repository      string `json:"repository"`
	Commit          string `json:"commit"`
	SourceSHA256    string `json:"sourceSHA256"`
	ExecutionSHA256 string `json:"executionSHA256"`
}

func readReinstallManifest() reinstallManifest {
	var m reinstallManifest
	if err := json.Unmarshal(reinstallManifestJSON, &m); err != nil {
		panic("installers: reinstall/manifest.json: " + err.Error())
	}
	return m
}

// ReinstallScript returns the pinned reinstall script as the executor's DD
// task takes it. The digest is the one its manifest records, not one computed
// here, so the engine's integrity check refuses a script that differs.
func ReinstallScript() executor.Asset {
	return executor.Asset{Data: reinstallScript, SHA256: readReinstallManifest().ExecutionSHA256}
}

// ReinstallCommit is the pinned bin456789/reinstall commit, shortened.
func ReinstallCommit() string {
	if c := readReinstallManifest().Commit; len(c) >= 8 {
		return c[:8]
	}
	return ""
}

type gostPin struct {
	URL       string `json:"url"`
	SHA256    string `json:"sha256"`
	BinSHA256 string `json:"bin_sha256"`
}

var pinnedEngine = regexp.MustCompile(`(?m)^readonly PINNED_ENGINE_VERSION="(v[0-9.]+)"$`)
var gostRelease = regexp.MustCompile(`/download/(v[0-9.]+)/`)

// EngineVersion is the node engine release the installer pins.
func EngineVersion() string {
	if m := pinnedEngine.FindSubmatch(nodeScript); m != nil {
		return string(m[1])
	}
	return ""
}

// GostVersion is the pinned GOST release.
func GostVersion() string {
	var pins map[string]gostPin
	if json.Unmarshal(gostJSON, &pins) != nil {
		return ""
	}
	if m := gostRelease.FindStringSubmatch(pins["amd64"].URL); m != nil {
		return m[1]
	}
	return ""
}

// NewEngine returns an executor engine with the pinned GOST archives, which
// relay tasks download onto the relay server and check before use. The
// binary digests let a relay reuse the copy already checked on the server.
// GostCache stays nil: this program never pushes GOST over SSH, so a relay
// tries the server's copy, GitHub, then the built-in acceleration prefixes.
func NewEngine() *executor.Engine {
	var pins map[string]gostPin
	if err := json.Unmarshal(gostJSON, &pins); err != nil {
		panic("installers: gost.json: " + err.Error())
	}
	e := executor.NewEngine()
	e.GostAMD64URL, e.GostAMD64SHA256, e.GostAMD64BinSHA256 = pins["amd64"].URL, pins["amd64"].SHA256, pins["amd64"].BinSHA256
	e.GostARM64URL, e.GostARM64SHA256, e.GostARM64BinSHA256 = pins["arm64"].URL, pins["arm64"].SHA256, pins["arm64"].BinSHA256
	return e
}
