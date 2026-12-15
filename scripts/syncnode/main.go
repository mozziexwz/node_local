// Command syncnode copies the executor engine, the node installer and the
// pinned reinstall script (DD) from a tagged release of the website
// repository (mozziexwz/node) and records their origin in UPSTREAM.json. Synced files are never edited by hand; local
// additions live in internal/executor/local_*.go, which syncing leaves alone.
//
// Run it from the repository root:
//
//	go run ./scripts/syncnode -tag v2.7.0 [-source ..\MSBOOST.DE]
//	go run ./scripts/syncnode -check [-source path]
//
// -check regenerates every synced file from the commit in UPSTREAM.json and
// fails if anything differs, so CI can prove the copies are untouched.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	repository    = "https://github.com/mozziexwz/node"
	executorDir   = "internal/executor"
	fixtureDir    = executorDir + "/testdata"
	installerPath = "installers/node/msboost.sh"
	gostEnvPath   = "deploy/install-agent.sh"
	gostJSONPath  = "installers/gost.json"
	reinstallDir  = "installers/reinstall"
	manifestPath  = "UPSTREAM.json"
)

// reinstallFiles are the pinned bin456789/reinstall script as the website
// runs it, the unmodified upstream copy, their manifest and the licence.
var reinstallFiles = []string{"LICENSE", "manifest.json", "reinstall.sh", "reinstall.upstream.sh"}

// Files of the executor package the local edition does not use: the website
// polling client, agent health and self-upgrade code, the administrator's SFTP backup
// helper, and the website's upgrade and fetch test, which checks the
// website's wording: the local edition upgrades and fetches through
// UpgradeWithProgress and FetchConfig with its own messages
// (local_diagnostics.go), tested in local_deploy_test.go and
// local_fetch_test.go.
var excluded = map[string]bool{
	"health.go":              true,
	"health_test.go":         true,
	"upgrade.go":             true,
	"upgrade_test.go":        true,
	"client.go":              true,
	"client_test.go":         true,
	"slots_test.go":          true,
	"node_upgrade_test.go":   true,
	"sftp_ownership.go":      true,
	"sftp_ownership_test.go": true,
}

type file struct {
	Path    string `json:"path"`
	From    string `json:"from"`
	SHA256  string `json:"sha256"`
	Derived bool   `json:"derived,omitempty"`
}

type manifest struct {
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Commit     string `json:"commit"`
	Files      []file `json:"files"`
}

type synced struct {
	file
	data []byte
}

func main() {
	tag := flag.String("tag", "", "website release tag to copy from, e.g. v2.7.0")
	source := flag.String("source", filepath.Join("..", "MSBOOST.DE"), "local clone of mozziexwz/node")
	check := flag.Bool("check", false, "verify the synced files against UPSTREAM.json instead of copying")
	flag.Parse()
	if err := run(*tag, *source, *check); err != nil {
		fmt.Fprintln(os.Stderr, "syncnode:", err)
		os.Exit(1)
	}
}

func run(tag, source string, check bool) error {
	mod, err := os.ReadFile("go.mod")
	if err != nil || !bytes.HasPrefix(mod, []byte("module github.com/mozziexwz/node_local\n")) {
		return errors.New("run from the node_local repository root")
	}
	if check {
		return verify(source)
	}
	if tag == "" {
		return errors.New("-tag is required")
	}
	commit, err := git(source, "rev-parse", "--verify", tag+"^{commit}")
	if err != nil {
		return err
	}
	files, err := collect(source, strings.TrimSpace(string(commit)))
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.FromSlash(f.Path)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.FromSlash(f.Path), f.data, 0o644); err != nil {
			return err
		}
		keep[f.Path] = true
	}
	stale, err := staleExecutorFiles(keep)
	if err != nil {
		return err
	}
	for _, p := range stale {
		if err := os.Remove(filepath.FromSlash(p)); err != nil {
			return err
		}
		fmt.Println("removed", p)
	}
	m := manifest{Repository: repository, Tag: tag, Commit: strings.TrimSpace(string(commit))}
	for _, f := range files {
		m.Files = append(m.Files, f.file)
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(manifestPath, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("synced %d files from %s (%s)\n", len(files), tag, m.Commit[:12])
	return nil
}

// verify regenerates the synced files from the recorded commit and compares
// them with the working tree byte for byte.
func verify(source string) error {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("%s: %w", manifestPath, err)
	}
	if tagged, err := git(source, "rev-parse", "--verify", m.Tag+"^{commit}"); err != nil || strings.TrimSpace(string(tagged)) != m.Commit {
		return fmt.Errorf("tag %s does not point to recorded commit %s", m.Tag, m.Commit)
	}
	files, err := collect(source, m.Commit)
	if err != nil {
		return err
	}
	var problems []string
	keep := map[string]bool{}
	recorded := map[string]file{}
	for _, f := range m.Files {
		recorded[f.Path] = f
	}
	for _, f := range files {
		keep[f.Path] = true
		if recorded[f.Path] != f.file {
			problems = append(problems, f.Path+": differs from UPSTREAM.json")
		}
		local, err := os.ReadFile(filepath.FromSlash(f.Path))
		if err != nil || !bytes.Equal(local, f.data) {
			problems = append(problems, f.Path+": differs from "+m.Tag)
		}
	}
	if len(m.Files) != len(files) {
		problems = append(problems, "UPSTREAM.json lists a different set of files")
	}
	stale, err := staleExecutorFiles(keep)
	if err != nil {
		return err
	}
	for _, p := range stale {
		problems = append(problems, p+": not from "+m.Tag+" and not a local_* file")
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	fmt.Printf("%d synced files match %s (%s)\n", len(files), m.Tag, m.Commit[:12])
	return nil
}

func collect(source, commit string) ([]synced, error) {
	list, err := git(source, "ls-tree", "-r", "--name-only", commit, "--", executorDir)
	if err != nil {
		return nil, err
	}
	var out []synced
	for _, p := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		if !syncExecutorFile(p) {
			continue
		}
		f, err := blob(source, commit, p, p)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	installer, err := blob(source, commit, installerPath, installerPath)
	if err != nil {
		return nil, err
	}
	out = append(out, installer)
	gost, err := gostPins(source, commit)
	if err != nil {
		return nil, err
	}
	out = append(out, gost)
	reinstall, err := reinstallScripts(source, commit)
	if err != nil {
		return nil, err
	}
	out = append(out, reinstall...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

// reinstallScripts copies installers/reinstall and checks both scripts
// against the digests their manifest records, so a release whose manifest
// and script disagree is never synced.
func reinstallScripts(source, commit string) ([]synced, error) {
	var out []synced
	files := map[string]synced{}
	for _, name := range reinstallFiles {
		p := reinstallDir + "/" + name
		f, err := blob(source, commit, p, p)
		if err != nil {
			return nil, err
		}
		files[name] = f
		out = append(out, f)
	}
	var m struct {
		Commit          string `json:"commit"`
		SourceSHA256    string `json:"sourceSHA256"`
		ExecutionSHA256 string `json:"executionSHA256"`
	}
	if err := json.Unmarshal(files["manifest.json"].data, &m); err != nil {
		return nil, fmt.Errorf("%s/manifest.json: %w", reinstallDir, err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(m.Commit) {
		return nil, fmt.Errorf("%s/manifest.json: invalid commit", reinstallDir)
	}
	if files["reinstall.sh"].SHA256 != m.ExecutionSHA256 {
		return nil, fmt.Errorf("%s/reinstall.sh does not match executionSHA256 in its manifest", reinstallDir)
	}
	if files["reinstall.upstream.sh"].SHA256 != m.SourceSHA256 {
		return nil, fmt.Errorf("%s/reinstall.upstream.sh does not match sourceSHA256 in its manifest", reinstallDir)
	}
	return out, nil
}

func blob(source, commit, from, to string) (synced, error) {
	data, err := git(source, "cat-file", "blob", commit+":"+from)
	if err != nil {
		return synced{}, err
	}
	return synced{file{Path: to, From: from, SHA256: digest(data)}, data}, nil
}

// gostPins turns the executor's pinned GOST archives into installers/gost.json.
// The website's agent installer writes them into the executor environment as
// GOST_<ARCH>_URL=, GOST_<ARCH>_SHA256= (the archive) and
// GOST_<ARCH>_BIN_SHA256= (the extracted binary, which lets a relay reuse the
// copy already on the server) lines.
func gostPins(source, commit string) (synced, error) {
	env, err := git(source, "cat-file", "blob", commit+":"+gostEnvPath)
	if err != nil {
		return synced{}, err
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(env), "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && strings.HasPrefix(key, "GOST_") {
			values[key] = value
		}
	}
	url := regexp.MustCompile(`^https://github\.com/go-gost/gost/releases/download/v[0-9.]+/gost_[0-9.]+_linux_(amd64|arm64)\.tar\.gz$`)
	sum := regexp.MustCompile(`^[0-9a-f]{64}$`)
	pins := map[string]map[string]string{}
	for _, arch := range []string{"amd64", "arm64"} {
		prefix := "GOST_" + strings.ToUpper(arch)
		u, s, b := values[prefix+"_URL"], values[prefix+"_SHA256"], values[prefix+"_BIN_SHA256"]
		if !url.MatchString(u) || !strings.HasSuffix(u, "_linux_"+arch+".tar.gz") || !sum.MatchString(s) || !sum.MatchString(b) {
			return synced{}, fmt.Errorf("%s: missing or invalid GOST pin for %s", gostEnvPath, arch)
		}
		pins[arch] = map[string]string{"url": u, "sha256": s, "bin_sha256": b}
	}
	data, err := json.MarshalIndent(pins, "", "  ")
	if err != nil {
		return synced{}, err
	}
	data = append(data, '\n')
	return synced{file{Path: gostJSONPath, From: gostEnvPath, SHA256: digest(data), Derived: true}, data}, nil
}

func syncExecutorFile(p string) bool {
	if strings.HasPrefix(path.Base(p), "local_") {
		return false
	}
	if path.Dir(p) == fixtureDir {
		return path.Ext(p) == ".py"
	}
	return path.Dir(p) == executorDir && !excluded[path.Base(p)] && (path.Ext(p) == ".go" || path.Ext(p) == ".py")
}

// Only manage Python fixtures directly under testdata. Other test assets
// and local_* files belong to the local edition.
func staleExecutorFiles(keep map[string]bool) ([]string, error) {
	var stale []string
	for _, dir := range []string{executorDir, fixtureDir} {
		entries, err := os.ReadDir(filepath.FromSlash(dir))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			p := dir + "/" + e.Name()
			if e.IsDir() || strings.HasPrefix(e.Name(), "local_") || keep[p] {
				continue
			}
			if dir == fixtureDir && !syncExecutorFile(p) {
				continue
			}
			stale = append(stale, p)
		}
	}
	return stale, nil
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
