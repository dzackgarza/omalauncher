package main

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

var buildDir string

func TestMain(m *testing.M) {
	var err error
	buildDir, err = os.MkdirTemp("", "oma-binaries-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(buildDir)
	m.Run()
}

func build(t *testing.T, arch string) string {
	t.Helper()
	if p := os.Getenv("OMA_TEST_BINARY"); p != "" && arch == runtime.GOARCH {
		return p
	}
	out := filepath.Join(buildDir, "oma-initd-"+arch)
	if _, err := os.Stat(out); err == nil {
		return out
	}
	cmd := exec.Command("../../scripts/build-systemd-compat.sh", arch, out)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v %s", e, b)
	}
	return out
}
func TestGuestTargets(t *testing.T) {
	arches := []string{runtime.GOARCH, "arm64"}
	if os.Getenv("OMA_TEST_BINARY") != "" {
		arches = []string{runtime.GOARCH}
	}
	for _, arch := range arches {
		path := build(t, arch)
		f, e := elf.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		if arch == "arm64" && f.Machine != elf.EM_AARCH64 || arch == "amd64" && f.Machine != elf.EM_X86_64 {
			t.Fatal(f.Machine)
		}
		libs, e := f.ImportedLibraries()
		if e != nil {
			t.Fatal(e)
		}
		t.Log(arch, f.Machine, libs)
		f.Close()
	}
}
