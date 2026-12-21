package api

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type uninstallEnv struct {
	t       *testing.T
	root    string
	goploy  string // GOPLOY_DIR
	traefik string
	log     string
	bin     string
}

// newUninstallEnv builds a fake host in a temp dir: a docker shim that only logs calls, and a
// GOPLOY_DIR with the files an installer leaves behind. Nothing outside the temp dir is touched.
func newUninstallEnv(t *testing.T, composeMarker string) *uninstallEnv {
	t.Helper()
	base := t.TempDir()
	e := &uninstallEnv{
		t: t, root: repoRootFromServerAPI(t),
		goploy:  filepath.Join(base, "opt", "goploy"),
		traefik: filepath.Join(base, "etc", "goploy", "traefik"),
		log:     filepath.Join(base, "docker.log"),
		bin:     filepath.Join(base, "bin"),
	}
	for _, d := range []string{e.bin, filepath.Join(e.goploy, "data", "sqlite"), filepath.Join(e.goploy, "src"), filepath.Join(e.traefik, "dynamic")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, body string) {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(e.goploy, "docker-compose.yml"), "services:\n  x:\n    container_name: "+composeMarker+"\n")
	write(filepath.Join(e.goploy, ".env"), "GOPLOY_AUTH_SECRET=keepme\n")
	write(filepath.Join(e.goploy, "data", "sqlite", "goploy.db"), "db")
	write(filepath.Join(e.traefik, "acme.json"), "{}")
	write(filepath.Join(e.traefik, "dynamic", "route-web.yml"), "http: {}")

	shim := `#!/usr/bin/env bash
echo "$*" >> "$DOCKER_LOG"
case "$1" in
  ps)
    if [[ "$*" == *"label=goploy.service.id"* ]]; then echo goploy-app-web-1; fi ;;
  inspect)
    if [[ "$*" == *"-f"* ]]; then echo web-data; exit 0; fi
    for n in $DOCKER_PRESENT; do [[ "$2" == "$n" ]] && exit 0; done; exit 1 ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(e.bin, "docker"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *uninstallEnv) env() []string {
	return append(os.Environ(),
		"PATH="+e.bin+":"+os.Getenv("PATH"),
		"INSTALL_SH="+filepath.Join(e.root, "install.sh"),
		"T_DIR="+e.goploy, "T_TRAEFIK="+e.traefik,
		"DOCKER_LOG="+e.log, "DOCKER_PRESENT=goploy-server goploy-agent",
	)
}

func (e *uninstallEnv) run(vars, call string) (string, error) {
	script := `GOPLOY_INSTALLER_LIB_ONLY=1 source "$INSTALL_SH"; GOPLOY_DIR="$T_DIR"; GOPLOY_TRAEFIK_ROOT="$T_TRAEFIK"; set +e; ` + vars + "; " + call
	cmd := exec.Command("bash", "-c", script)
	cmd.Env = e.env()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (e *uninstallEnv) dockerCalls() string {
	b, _ := os.ReadFile(e.log)
	return string(b)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestUninstallMasterKeepsDataByDefault(t *testing.T) {
	e := newUninstallEnv(t, "goploy-server")
	out, err := e.run("ASSUME_YES=1", "goploy_uninstall")
	if err != nil {
		t.Fatalf("uninstall failed: %v\n%s", err, out)
	}
	calls := e.dockerCalls()
	for _, want := range []string{"rm -f goploy-app-web-1", "compose -f " + filepath.Join(e.goploy, "docker-compose.yml"), "down --remove-orphans", "network rm goploy-network", "rmi -f goploy-agent:local"} {
		if !strings.Contains(calls, want) {
			t.Errorf("expected docker call containing %q, got:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "volume rm") {
		t.Errorf("service volumes must be kept without --purge:\n%s", calls)
	}
	for _, kept := range []string{filepath.Join(e.goploy, "data", "sqlite", "goploy.db"), filepath.Join(e.goploy, ".env"), filepath.Join(e.traefik, "acme.json")} {
		if !exists(kept) {
			t.Errorf("%s must survive a default uninstall", kept)
		}
	}
	for _, gone := range []string{filepath.Join(e.goploy, "src"), filepath.Join(e.goploy, "docker-compose.yml"), filepath.Join(e.traefik, "dynamic", "route-web.yml")} {
		if exists(gone) {
			t.Errorf("%s should have been removed", gone)
		}
	}
	if !strings.Contains(out, "Workers enrolled to this master") {
		t.Errorf("master uninstall must warn about orphaned workers:\n%s", out)
	}
}

func TestUninstallPurgeRemovesEverythingIncludingServiceVolumes(t *testing.T) {
	e := newUninstallEnv(t, "goploy-server")
	out, err := e.run("ASSUME_YES=1; PURGE=1", "goploy_uninstall")
	if err != nil {
		t.Fatalf("purge failed: %v\n%s", err, out)
	}
	if !strings.Contains(e.dockerCalls(), "volume rm -f web-data") {
		t.Errorf("purge must remove volumes mounted by deployed services:\n%s", e.dockerCalls())
	}
	if exists(e.goploy) || exists(e.traefik) {
		t.Errorf("purge must delete %s and %s", e.goploy, e.traefik)
	}
}

func TestUninstallDryRunChangesNothing(t *testing.T) {
	e := newUninstallEnv(t, "goploy-agent")
	out, err := e.run("DRY_RUN=1; PURGE=1", "goploy_uninstall")
	if err != nil {
		t.Fatalf("dry run failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "dry run") || !strings.Contains(out, "worker") {
		t.Errorf("dry run should announce itself and detect the worker:\n%s", out)
	}
	for _, mutating := range []string{"rm ", "down", "rmi", "network rm", "volume rm"} {
		if strings.Contains(e.dockerCalls(), mutating) {
			t.Errorf("dry run executed a mutating docker call %q:\n%s", mutating, e.dockerCalls())
		}
	}
	if !exists(filepath.Join(e.goploy, "data", "sqlite", "goploy.db")) || !exists(filepath.Join(e.goploy, "src")) {
		t.Error("dry run deleted files")
	}
}

func TestUninstallWithoutTerminalOrYesRefuses(t *testing.T) {
	e := newUninstallEnv(t, "goploy-server")
	// setsid detaches from any controlling terminal, as under `curl | bash` in CI or cron.
	cmd := exec.Command("setsid", "-w", "bash", "-c", `GOPLOY_INSTALLER_LIB_ONLY=1 source "$INSTALL_SH"; GOPLOY_DIR="$T_DIR"; GOPLOY_TRAEFIK_ROOT="$T_TRAEFIK"; goploy_uninstall </dev/null || echo "exit=$?"`)
	cmd.Env = e.env()
	out, _ := cmd.CombinedOutput()
	if !strings.Contains(string(out), "exit=1") || strings.Contains(e.dockerCalls(), "rm -f") {
		t.Fatalf("must refuse to act without confirmation:\n%s\n%s", out, e.dockerCalls())
	}
	if !exists(filepath.Join(e.goploy, "docker-compose.yml")) {
		t.Error("nothing may be touched when confirmation is missing")
	}
}

func TestUninstallNothingInstalled(t *testing.T) {
	e := newUninstallEnv(t, "unrelated")
	_ = os.Remove(filepath.Join(e.goploy, "docker-compose.yml"))
	out, err := e.run("ASSUME_YES=1", "goploy_uninstall")
	if err != nil || !strings.Contains(out, "Nothing to do") {
		t.Fatalf("expected a clean no-op, got err=%v\n%s", err, out)
	}
}

// safe_rm_dir is the only place that runs rm -rf on a user-influenced path (GOPLOY_DIR); it must
// refuse anything that is not clearly a GoPloy directory. The function body is exercised in dry-run
// mode so a regression cannot delete anything.
func TestSafeRmDirRefusesDangerousPaths(t *testing.T) {
	e := newUninstallEnv(t, "goploy-server")
	for _, bad := range []string{"/", "/opt", "/etc", "/home/user", "relative/goploy", ""} {
		out, err := e.run("DRY_RUN=1", `safe_rm_dir "`+bad+`"; echo "rc=$?"`)
		if err != nil || !strings.Contains(out, "rc=1") || strings.Contains(out, "[dry-run] rm") {
			t.Errorf("safe_rm_dir must refuse %q, got:\n%s", bad, out)
		}
	}
	out, _ := e.run("DRY_RUN=1", `safe_rm_dir "`+e.goploy+`"; echo "rc=$?"`)
	if !strings.Contains(out, "rc=0") {
		t.Errorf("safe_rm_dir should accept a goploy directory:\n%s", out)
	}
}
