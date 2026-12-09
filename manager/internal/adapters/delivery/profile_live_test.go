//go:build shippingintegration

package delivery

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeployPreservesInactiveProfileDefinition(t *testing.T) {
	root, err := os.MkdirTemp("/tmp/infra-manager-target", "profile-")
	if err != nil {
		t.Fatal(err)
	}
	project := "manager-test-" + filepath.Base(root)
	dir := filepath.Join(root, "app")
	release := filepath.Join(dir, ".manager", "releases", "test")
	if err = os.MkdirAll(release, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ids, _ := run(context.Background(), "", nil, "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+project)
		for _, id := range strings.Fields(string(ids)) {
			run(context.Background(), "", nil, "docker", "rm", "-f", id)
		}
		run(context.Background(), "", nil, "docker", "network", "rm", project+"_default")
		os.RemoveAll(root)
	})
	files := map[string]string{
		"compose.yaml": `services:
  api:
    image: alpine:3
    command: ["sleep", "3600"]
    healthcheck: {test: ["CMD", "true"], interval: 1s, timeout: 1s, retries: 2}
  migrate:
    image: alpine:3
    command: ["false"]
    profiles: [tools]
`,
		"manager.override.yaml":      "services:\n  migrate:\n    mem_limit: 64m\n",
		"manager.override.prev.yaml": "services: {}\n",
		"apply.sh":                   applyScript,
		"restore.list":               "",
		"repos":                      "",
	}
	for name, data := range files {
		if err = os.WriteFile(filepath.Join(release, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := run(context.Background(), "", nil, "sh", filepath.Join(release, "apply.sh"), dir, release, project, "api", filepath.Join(root, "data"), root, "deploy", "-", "0")
	if err != nil {
		preflight, _ := os.ReadFile(filepath.Join(release, "preflight.err"))
		t.Fatalf("deploy: %v: %s\n%s", err, out, preflight)
	}
	data, err := os.ReadFile(filepath.Join(dir, "compose.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Services map[string]struct {
			Image    string   `json:"image"`
			Profiles []string `json:"profiles"`
		} `json:"services"`
	}
	if err = json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	migrate := manifest.Services["migrate"]
	if migrate.Image != "alpine:3" || len(migrate.Profiles) != 1 || migrate.Profiles[0] != "tools" {
		t.Fatalf("inactive tool definition lost: %+v", migrate)
	}
	if ids := sh(t, "", "docker", "ps", "-aq", "--filter", "label=com.docker.compose.project="+project, "--filter", "label=com.docker.compose.service=migrate"); ids != "" {
		t.Fatal("inactive migration was unexpectedly started")
	}
}
