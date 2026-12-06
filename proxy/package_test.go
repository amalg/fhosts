package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

type manifest struct {
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Type    string   `json:"type"`
	Allowed []string `json:"allowed_extensions"`
}

func requireUnixShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("archives are assembled and installed by these scripts on unix only")
	}
}

// packageTarget packages a stand-in binary for target and returns the archive's files.
func packageTarget(t *testing.T, target, archive string) map[string][]byte {
	t.Helper()
	work := t.TempDir()
	bin := filepath.Join(work, "built")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "../scripts/package.sh", target, bin, work)
	cmd.Env = append(os.Environ(), "VERSION=v9.9.9")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("package %s: %v\n%s", target, err, out)
	}
	path := filepath.Join(work, archive)
	if filepath.Ext(path) == ".zip" {
		return readZip(t, path)
	}
	return readTarGz(t, path)
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	files := map[string][]byte{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = readAll(t, rc)
		rc.Close()
	}
	return files
}

func readTarGz(t *testing.T, path string) map[string][]byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for r := tar.NewReader(gz); ; {
		header, err := r.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		files[header.Name] = readAll(t, r)
	}
}

func readAll(t *testing.T, r io.Reader) []byte {
	t.Helper()
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func parseManifest(t *testing.T, data []byte) manifest {
	t.Helper()
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest: %v\n%s", err, data)
	}
	if m.Name != "fhosts_proxy" || m.Type != "stdio" || !slices.Equal(m.Allowed, []string{"fhosts@local"}) {
		t.Errorf("manifest identity changed: %+v", m)
	}
	return m
}

func assertEntries(t *testing.T, files map[string][]byte, want ...string) {
	t.Helper()
	var got []string
	for name := range files {
		got = append(got, name)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("archive holds %v, want %v", got, want)
	}
}

func TestWindowsArchive(t *testing.T) {
	requireUnixShell(t)
	files := packageTarget(t, "windows-arm64", "fhosts-proxy_v9.9.9_windows-arm64.zip")
	assertEntries(t, files, "LICENSE", "README.md", "fhosts-proxy.exe", "fhosts_proxy.json", "install.bat", "uninstall.bat")
	if got := parseManifest(t, files["fhosts_proxy.json"]).Path; got != "fhosts-proxy.exe" {
		t.Errorf("windows manifest path %q, want one relative to the manifest", got)
	}
}

func TestUnixArchive(t *testing.T) {
	requireUnixShell(t)
	for _, target := range []string{"linux-amd64", "darwin-arm64"} {
		files := packageTarget(t, target, "fhosts-proxy_v9.9.9_"+target+".tar.gz")
		assertEntries(t, files, "LICENSE", "README.md", "fhosts-proxy", "fhosts_proxy.json", "install.sh", "native-host-dir.sh", "uninstall.sh")
	}
}

func registeredManifest(home string) string {
	dir := ".mozilla/native-messaging-hosts"
	if runtime.GOOS == "darwin" {
		dir = "Library/Application Support/Mozilla/NativeMessagingHosts"
	}
	return filepath.Join(home, dir, "fhosts_proxy.json")
}

func TestInstallRegistersAndUninstallRemoves(t *testing.T) {
	requireUnixShell(t)
	target := runtime.GOOS + "-" + runtime.GOARCH
	files := packageTarget(t, target, "fhosts-proxy_v9.9.9_"+target+".tar.gz")

	// Spaces and ampersands are legal in folder names and must survive registration.
	root := t.TempDir()
	unpacked := filepath.Join(root, "my tools & stuff")
	home := filepath.Join(root, "home dir")
	if err := os.MkdirAll(unpacked, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(unpacked, name), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(script string) {
		t.Helper()
		cmd := exec.Command("sh", filepath.Join(unpacked, script))
		cmd.Env = append(os.Environ(), "HOME="+home)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", script, err, out)
		}
	}

	run("install.sh")
	run("install.sh")
	data, err := os.ReadFile(registeredManifest(home))
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(unpacked, "fhosts-proxy"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := filepath.EvalSymlinks(parseManifest(t, data).Path)
	if err != nil || got != want {
		t.Errorf("registered helper %q (%v), want %q", got, err, want)
	}

	run("uninstall.sh")
	run("uninstall.sh")
	if _, err := os.Stat(registeredManifest(home)); !os.IsNotExist(err) {
		t.Errorf("manifest still registered: %v", err)
	}
}
