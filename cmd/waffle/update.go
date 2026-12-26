package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/minimagate/waffle/internal/model"
)

const releases = "https://api.github.com/repos/minimagate/waffle/releases/latest"

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

func update() int {
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1
	}
	if strings.Contains(self, "/Cellar/") {
		fmt.Println("waffle: installed with Homebrew; run brew upgrade waffle")
		return 0
	}
	client := &http.Client{Timeout: 2 * time.Minute}
	rel, err := newestRelease(client)
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle: finding the newest release:", err)
		return 1
	}
	version := strings.TrimPrefix(rel.Tag, "v")
	if version == model.Version {
		fmt.Println("waffle", model.Version, "is the newest release")
		return 0
	}
	name := fmt.Sprintf("waffle-%s-%s-%s.tar.gz", version, runtime.GOOS, runtime.GOARCH)
	bin, err := fetchBinary(client, rel, name)
	if err != nil {
		fmt.Fprintln(os.Stderr, "waffle:", err)
		return 1
	}
	if err := replaceFile(self, bin); err != nil {
		fmt.Fprintln(os.Stderr, "waffle: installing:", err)
		return 1
	}
	fmt.Printf("waffle: updated %s to %s at %s\n", model.Version, version, self)
	return 0
}

func newestRelease(client *http.Client) (release, error) {
	body, err := get(client, releases)
	if err != nil {
		return release{}, err
	}
	return decodeRelease(body)
}

func decodeRelease(body []byte) (release, error) {
	var rel release
	if err := json.Unmarshal(body, &rel); err != nil {
		return release{}, err
	}
	if rel.Tag == "" {
		return release{}, errors.New("there is no release yet")
	}
	return rel, nil
}

func fetchBinary(client *http.Client, rel release, name string) ([]byte, error) {
	var tarURL, sumsURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case name:
			tarURL = a.URL
		case "SHA256SUMS":
			sumsURL = a.URL
		}
	}
	if tarURL == "" || sumsURL == "" {
		return nil, fmt.Errorf("release %s has no %s for this machine", rel.Tag, name)
	}
	sums, err := get(client, sumsURL)
	if err != nil {
		return nil, err
	}
	archive, err := get(client, tarURL)
	if err != nil {
		return nil, err
	}
	if err := checkSum(sums, name, archive); err != nil {
		return nil, err
	}
	return untarWaffle(archive)
}

func checkSum(sums []byte, name string, data []byte) error {
	got := sha256.Sum256(data)
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && f[1] == name {
			if f[0] != hex.EncodeToString(got[:]) {
				return fmt.Errorf("%s does not match its checksum", name)
			}
			return nil
		}
	}
	return fmt.Errorf("SHA256SUMS has no line for %s", name)
}

func untarWaffle(archive []byte) ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New("the archive has no waffle binary")
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == "waffle" {
			return io.ReadAll(io.LimitReader(tr, 512<<20))
		}
	}
}

func replaceFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".waffle-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func get(client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "waffle/"+model.Version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 512<<20))
}
