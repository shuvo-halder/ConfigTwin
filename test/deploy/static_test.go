// Package deploy_test guards deployment configuration invariants without
// requiring a Docker runtime. Runtime validation is still required separately.
package deploy_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func repoFile(t *testing.T, relative string) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not resolve test file path")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	content, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil {
		t.Fatalf("read %s: %v", relative, err)
	}
	return string(content)
}

func TestDevelopmentComposeIsPrivate(t *testing.T) {
	content := repoFile(t, "compose.yaml")

	if !strings.Contains(content, `"127.0.0.1:${CONFIGTWIN_PORT:-8080}:8080"`) {
		t.Error("development Compose must publish the service on loopback only")
	}
	if regexp.MustCompile(`(?m)^\s+-\s+"8080:8080"\s*$`).MatchString(content) {
		t.Error("development Compose must not bind the service to all host interfaces")
	}
	if !strings.Contains(content, "configtwin-data:/var/lib/configtwin") {
		t.Error("development Compose must persist data in a named volume")
	}
}

func TestProductionTemplateIsPrivateAndHardened(t *testing.T) {
	content := repoFile(t, filepath.Join("deploy", "production", "compose.prod.template.yaml"))

	if regexp.MustCompile(`(?m)^\s+ports:\s*$`).MatchString(content) {
		t.Error("production template must not publish host ports")
	}
	if !regexp.MustCompile(`(?m)^\s+internal:\s+true\s*$`).MatchString(content) {
		t.Error("production template must use an internal-only network")
	}
	if !strings.Contains(content, "${CONFIGTWIN_IMAGE:?") {
		t.Error("production template must require an explicit image reference")
	}
	for _, required := range []string{
		`user: "65532:65532"`,
		"read_only: true",
		"no-new-privileges:true",
		"cap_drop:",
		`SESSION_COOKIE_SECURE: "true"`,
	} {
		if !strings.Contains(content, required) {
			t.Errorf("production template is missing %q", required)
		}
	}
}

func TestProductionEnvironmentExampleHasNoCredentials(t *testing.T) {
	content := repoFile(t, filepath.Join("deploy", "production", ".env.example"))

	if !strings.Contains(content, "@sha256:") {
		t.Error("production environment example must use a digest-pinned image placeholder")
	}
	for _, forbidden := range []string{"PASSWORD=", "TOKEN=", "SECRET=", "PRIVATE KEY"} {
		if strings.Contains(strings.ToUpper(content), forbidden) {
			t.Errorf("production environment example must not define %q", forbidden)
		}
	}
}

func TestMigrationsDoNotSeedDefaultAccounts(t *testing.T) {
	content := repoFile(t, filepath.Join("internal", "database", "migrations", "0001_initial.sql"))
	upper := strings.ToUpper(content)

	for _, forbidden := range []string{"INSERT INTO USERS", "DEFAULT PASSWORD", "DEFAULT ADMIN"} {
		if strings.Contains(upper, forbidden) {
			t.Errorf("initial migration must not contain %q", forbidden)
		}
	}
}

func TestServerManagementMigrationStoresOnlyHashes(t *testing.T) {
	content := repoFile(t, filepath.Join("internal", "database", "migrations", "0002_server_management.sql"))
	upper := strings.ToUpper(content)

	for _, required := range []string{"TOKEN_HASH", "CREDENTIAL_HASH"} {
		if !strings.Contains(upper, required) {
			t.Errorf("server management migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{"INSERT INTO", "TOKEN TEXT", "CREDENTIAL TEXT", "SECRET TEXT"} {
		if strings.Contains(upper, forbidden) {
			t.Errorf("server management migration must not contain %q", forbidden)
		}
	}
}

func TestSnapshotMigrationCascadesAndDoesNotSeedData(t *testing.T) {
	content := repoFile(t, filepath.Join("internal", "database", "migrations", "0003_config_snapshots.sql"))
	upper := strings.ToUpper(content)

	for _, required := range []string{"ON DELETE CASCADE", "REFERENCES SERVERS(ID)"} {
		if !strings.Contains(upper, required) {
			t.Errorf("snapshot migration is missing %q", required)
		}
	}
	for _, forbidden := range []string{"INSERT INTO", "SECRET", "TOKEN"} {
		if strings.Contains(upper, forbidden) {
			t.Errorf("snapshot migration must not contain %q", forbidden)
		}
	}
}

func TestDockerfileRunsAsNonRootWithHealthcheck(t *testing.T) {
	content := repoFile(t, "Dockerfile")

	for _, required := range []string{
		"USER 65532:65532",
		"HEALTHCHECK",
		"--chown=65532:65532",
	} {
		if !strings.Contains(content, required) {
			t.Errorf("Dockerfile is missing %q", required)
		}
	}
}
