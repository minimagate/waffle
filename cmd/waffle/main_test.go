package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/minimagate/waffle/internal/hook"
)

func TestBareResumeOpensThePicker(t *testing.T) {
	cases := []struct {
		in   []string
		out  []string
		pick bool
	}{
		{[]string{"-r"}, []string{}, true},
		{[]string{"-r", "-plan"}, []string{"-plan"}, true},
		{[]string{"-r", "20261226-221541-b1f977"}, []string{"-r", "20261226-221541-b1f977"}, false},
		{[]string{"-r=last"}, []string{"-r=last"}, false},
		{[]string{"-p", "x", "--", "-r"}, []string{"-p", "x", "--", "-r"}, false},
	}
	for _, c := range cases {
		out, pick := bareResume(c.in)
		if pick != c.pick || !slices.Equal(out, c.out) {
			t.Errorf("bareResume(%q) = %q, %v; want %q, %v", c.in, out, pick, c.out, c.pick)
		}
	}
}

func TestSetUpRexWritesEachPieceOnce(t *testing.T) {
	dir := t.TempDir()
	rex, home := filepath.Join(dir, "rex"), filepath.Join(dir, "waffle")
	hooks := filepath.Join(home, "hooks.json")
	_ = os.MkdirAll(rex, 0o755)
	_ = os.WriteFile(filepath.Join(rex, "init.lua"), []byte(`rex.bind("cmd+b", "client.sidebar.toggle")`), 0o644)
	done, err := setUpRex(rex, home, hooks)
	if err != nil || len(done) != 4 {
		t.Fatalf("first run: %v, %q", err, done)
	}
	init, _ := os.ReadFile(filepath.Join(rex, "init.lua"))
	if string(init) != "rex.bind(\"cmd+b\", \"client.sidebar.toggle\")\n"+rexRequire+"\n" {
		t.Fatalf("init.lua is %q", init)
	}
	if h, warn := hook.Load(hooks); len(warn) != 0 || !h.Has(hook.SessionStart) {
		t.Fatalf("the hook did not load: %v", warn)
	}
	if _, err := os.Stat(filepath.Join(home, "skills", "rex", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	if done, err := setUpRex(rex, home, hooks); err != nil || len(done) != 0 {
		t.Fatalf("second run changed %q, %v", done, err)
	}
}

func TestUpdateChecksTheArchive(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	bin := []byte("#!/bin/sh\necho waffle\n")
	_ = tw.WriteHeader(&tar.Header{Name: "waffle-1-darwin-arm64/README.md", Mode: 0o644, Size: 2, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("hi"))
	_ = tw.WriteHeader(&tar.Header{Name: "waffle-1-darwin-arm64/waffle", Mode: 0o755, Size: int64(len(bin)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(bin)
	_ = tw.Close()
	_ = zw.Close()
	sum := sha256.Sum256(buf.Bytes())
	sums := []byte(hex.EncodeToString(sum[:]) + "  waffle-1-darwin-arm64.tar.gz\n")
	if err := checkSum(sums, "waffle-1-darwin-arm64.tar.gz", buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := checkSum(sums, "waffle-1-darwin-arm64.tar.gz", append(buf.Bytes(), 0)); err == nil {
		t.Fatal("a changed archive passed its checksum")
	}
	got, err := untarWaffle(buf.Bytes())
	if err != nil || !bytes.Equal(got, bin) {
		t.Fatalf("got %q, %v", got, err)
	}
	path := filepath.Join(t.TempDir(), "waffle")
	_ = os.WriteFile(path, []byte("old"), 0o755)
	if err := replaceFile(path, got); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, bin) {
		t.Fatalf("replaced with %q", b)
	}
}

func TestDecodeReleaseLatestObject(t *testing.T) {
	rel, err := decodeRelease([]byte(`{"tag_name":"v1.0.1","assets":[{"name":"SHA256SUMS","browser_download_url":"https://example.com/sums"}]}`))
	if err != nil || rel.Tag != "v1.0.1" || len(rel.Assets) != 1 {
		t.Fatalf("rel=%+v err=%v", rel, err)
	}
	if _, err := decodeRelease([]byte(`{}`)); err == nil {
		t.Fatal("expected error for empty tag")
	}
}
