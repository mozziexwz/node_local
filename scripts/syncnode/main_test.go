package main

import (
	"os"
	"slices"
	"testing"
)

func TestSyncExecutorFiles(t *testing.T) {
	for _, name := range []string{"health.go", "health_test.go", "upgrade.go", "upgrade_test.go", "client.go", "local_fetch.go", "testdata/local_case.py", "testdata/nested/sample.py", "testdata/README.md"} {
		if syncExecutorFile(executorDir + "/" + name) {
			t.Errorf("unexpected sync of %s", name)
		}
	}
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(fixtureDir, 0755); err != nil {
		t.Fatal(err)
	}
	keep := map[string]bool{executorDir + "/engine.go": true, fixtureDir + "/tcp_probe_released.py": true}
	for p := range keep {
		if !syncExecutorFile(p) {
			t.Errorf("missing %s", p)
		}
	}
	for _, p := range []string{executorDir + "/local_fetch.go", fixtureDir + "/tcp_probe_released.py", fixtureDir + "/local_case.py", fixtureDir + "/README.md", fixtureDir + "/obsolete.py"} {
		if err := os.WriteFile(p, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	stale, err := staleExecutorFiles(keep)
	if err != nil || !slices.Equal(stale, []string{fixtureDir + "/obsolete.py"}) {
		t.Fatalf("stale files: %v, %v", stale, err)
	}
}
