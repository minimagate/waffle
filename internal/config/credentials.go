package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type credentials struct {
	Keys map[string]string          `json:"keys,omitempty"`
	MCP  map[string]json.RawMessage `json:"mcp,omitempty"`
}

func readCredentials() credentials {
	var c credentials
	b, err := os.ReadFile(CredentialsPath())
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if c.Keys == nil {
		c.Keys = map[string]string{}
	}
	if c.MCP == nil {
		c.MCP = map[string]json.RawMessage{}
	}
	return c
}

func withCredentials(change func(*credentials)) error {
	return changeCredentials(func(c *credentials) error {
		change(c)
		return nil
	})
}

func changeCredentials(change func(*credentials) error) error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(CredentialsPath()+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	c := readCredentials()
	if err := change(&c); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(Dir(), ".credentials-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), CredentialsPath())
}

func StoredKey(name string) string { return readCredentials().Keys[name] }

func StoreKey(name, key string) error {
	if name == "" {
		return errors.New("no name")
	}
	return withCredentials(func(c *credentials) {
		if key == "" {
			delete(c.Keys, name)
		} else {
			c.Keys[name] = key
		}
	})
}

func StoredMCP(name string, out any) bool {
	raw, ok := readCredentials().MCP[name]
	return ok && json.Unmarshal(raw, out) == nil
}

func StoreMCP(name string, v any) error {
	var raw json.RawMessage
	if v != nil {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		raw = b
	}
	return withCredentials(func(c *credentials) {
		if raw == nil {
			delete(c.MCP, name)
		} else {
			c.MCP[name] = raw
		}
	})
}

func UpdateMCP(name string, update func(cur json.RawMessage) (any, error)) error {
	return changeCredentials(func(c *credentials) error {
		v, err := update(c.MCP[name])
		if err != nil {
			return err
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		c.MCP[name] = b
		return nil
	})
}

func StoredNames() (keys, mcp []string) {
	c := readCredentials()
	for k := range c.Keys {
		keys = append(keys, k)
	}
	for k := range c.MCP {
		mcp = append(mcp, k)
	}
	return keys, mcp
}

func Protected() []string {
	return []string{Path(), HooksPath(), MCPPath(), CredentialsPath(), CredentialsPath() + ".lock", TrustDir()}
}

func ReadOwn(path, repoRoot string) ([]byte, error) {
	real, err := Own(path, repoRoot)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(real)
}

func Own(path, repoRoot string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if repoRoot != "" && within(repoRoot, path) {
		root := repoRoot
		if r, err := filepath.EvalSymlinks(repoRoot); err == nil {
			root = r
		}
		if !within(root, real) {
			return "", fmt.Errorf("%s points outside the repository; not read", path)
		}
	}
	st, err := os.Stat(real)
	if err != nil {
		return "", err
	}
	for _, p := range Protected() {
		if pr, err := filepath.EvalSymlinks(p); err == nil && within(pr, real) {
			return "", fmt.Errorf("%s is waffle's own configuration; not read", path)
		}
		if pst, err := os.Stat(p); err == nil && os.SameFile(st, pst) {
			return "", fmt.Errorf("%s is waffle's own configuration; not read", path)
		}
	}
	return real, nil
}

func within(root, path string) bool {
	rel, err := filepath.Rel(strings.ToLower(filepath.Clean(root)), strings.ToLower(filepath.Clean(path)))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
