// Package appupdate implements the versioned, integrity-checked desktop update channel.
package appupdate

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const Current = "1.3.0"
const Base = "https://raw.githubusercontent.com/therealwillymints-sketch/hoda-battle-lab/main/"
const maxPayload = 40 << 20

var versionPattern = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)
var files = []string{"BattleLab.exe", "BattleLab-Engine.exe", "WebView2Loader.dll"}

type Manifest struct {
	Version string `json:"version"`
	Size    int64  `json:"size"`
	SHA256  string `json:"sha256"`
	Parts   int    `json:"parts"`
	Notes   string `json:"notes"`
}
type Client struct {
	Base string
	HTTP *http.Client
}

func New() Client {
	return Client{Base, &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error { return errors.New("unexpected download redirect") }}}
}
func (m Manifest) Validate() error {
	h, e := hex.DecodeString(m.SHA256)
	if !versionPattern.MatchString(m.Version) || m.Size <= 0 || m.Size > maxPayload || m.Parts < 1 || m.Parts > 512 || e != nil || len(h) != 32 {
		return errors.New("invalid application update manifest")
	}
	return nil
}
func Newer(a, b string) bool {
	if !versionPattern.MatchString(a) || !versionPattern.MatchString(b) {
		return false
	}
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range aa {
		x, _ := strconv.Atoi(aa[i])
		y, _ := strconv.Atoi(bb[i])
		if x != y {
			return x > y
		}
	}
	return false
}
func (c Client) get(path string, limit int64) ([]byte, error) {
	req, e := http.NewRequest("GET", c.Base+path, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "HoDA-Battle-Lab/"+Current)
	r, e := c.HTTP.Do(req)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("update server HTTP %d", r.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if e != nil {
		return nil, e
	}
	if int64(len(b)) > limit {
		return nil, errors.New("update response too large")
	}
	return b, nil
}
func (c Client) Check() (Manifest, error) {
	var m Manifest
	b, e := c.get("updates/latest.json", 65536)
	if e != nil {
		return m, e
	}
	if e = json.Unmarshal(b, &m); e != nil {
		return m, e
	}
	return m, m.Validate()
}
func Verify(m Manifest, b []byte) error {
	if e := m.Validate(); e != nil {
		return e
	}
	h := sha256.Sum256(b)
	if int64(len(b)) != m.Size || !strings.EqualFold(hex.EncodeToString(h[:]), m.SHA256) {
		return errors.New("update size or SHA-256 mismatch")
	}
	return nil
}
func (c Client) Download(m Manifest) ([]byte, error) {
	if e := m.Validate(); e != nil {
		return nil, e
	}
	if !Newer(m.Version, Current) {
		return nil, errors.New("update is not newer than installed")
	}
	var b bytes.Buffer
	for i := 0; i < m.Parts; i++ {
		part, e := c.get(fmt.Sprintf("releases/v%s/part-%03d", m.Version, i), min(m.Size-int64(b.Len()), 2<<20))
		if e != nil {
			return nil, e
		}
		if len(part) == 0 {
			return nil, errors.New("empty update part")
		}
		b.Write(part)
	}
	return b.Bytes(), Verify(m, b.Bytes())
}
func unpack(m Manifest, b []byte, dir string) error {
	if e := Verify(m, b); e != nil {
		return e
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return e
	}
	if len(z.File) != len(files) {
		return errors.New("unexpected update archive entries")
	}
	seen := map[string]bool{}
	for _, f := range z.File {
		allowed := false
		for _, name := range files {
			if f.Name == name {
				allowed = true
			}
		}
		if !allowed || seen[f.Name] || !f.Mode().IsRegular() || f.UncompressedSize64 > 32<<20 {
			return errors.New("invalid update archive entry")
		}
		seen[f.Name] = true
		r, e := f.Open()
		if e != nil {
			return e
		}
		data, e := io.ReadAll(io.LimitReader(r, 32<<20+1))
		r.Close()
		if e != nil {
			return e
		}
		if len(data) < 64 || len(data) > 32<<20 || string(data[:2]) != "MZ" {
			return errors.New("invalid Windows binary")
		}
		if e = os.WriteFile(filepath.Join(dir, f.Name), data, 0700); e != nil {
			return e
		}
	}
	return nil
}
func Prepare(c Client, m Manifest, appDir, exe string) (string, error) {
	b, e := c.Download(m)
	if e != nil {
		return "", e
	}
	stage, e := os.MkdirTemp(appDir, ".hoda-stage-")
	if e != nil {
		return "", e
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(stage)
		}
	}()
	if e = unpack(m, b, stage); e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(stage, "payload.zip"), b, 0600); e != nil {
		return "", e
	}
	j, _ := json.Marshal(m)
	if e = os.WriteFile(filepath.Join(stage, "manifest.json"), j, 0600); e != nil {
		return "", e
	}
	helper, e := os.ReadFile(exe)
	if e != nil {
		return "", e
	}
	if e = os.WriteFile(filepath.Join(stage, "helper.exe"), helper, 0700); e != nil {
		return "", e
	}
	ok = true
	return stage, nil
}

// Apply verifies again, takes a backup, and rolls back every moved file if installation fails.
func Apply(stage string) (string, error) {
	stage, e := filepath.Abs(stage)
	if e != nil {
		return "", e
	}
	if !strings.HasPrefix(filepath.Base(stage), ".hoda-stage-") {
		return "", errors.New("invalid staging directory")
	}
	app := filepath.Dir(stage)
	j, e := os.ReadFile(filepath.Join(stage, "manifest.json"))
	if e != nil {
		return "", e
	}
	var m Manifest
	if e = json.Unmarshal(j, &m); e != nil {
		return "", e
	}
	if !Newer(m.Version, Current) {
		return "", errors.New("invalid update version")
	}
	b, e := os.ReadFile(filepath.Join(stage, "payload.zip"))
	if e != nil {
		return "", e
	}
	if e = unpack(m, b, stage); e != nil {
		return "", e
	}
	backup, e := os.MkdirTemp(app, ".hoda-backup-")
	if e != nil {
		return "", e
	}
	moved := []string{}
	installed := []string{}
	fail := func(cause error) (string, error) {
		var errs []error
		errs = append(errs, cause)
		for _, name := range installed {
			if e := os.Remove(filepath.Join(app, name)); e != nil {
				errs = append(errs, e)
			}
		}
		for _, name := range moved {
			if e := os.Rename(filepath.Join(backup, name), filepath.Join(app, name)); e != nil {
				errs = append(errs, e)
			}
		}
		return backup, errors.Join(errs...)
	}
	for _, name := range files {
		dest := filepath.Join(app, name)
		if e = os.Rename(dest, filepath.Join(backup, name)); e != nil {
			return fail(e)
		}
		moved = append(moved, name)
		if e = os.Rename(filepath.Join(stage, name), dest); e != nil {
			return fail(e)
		}
		installed = append(installed, name)
	}
	return backup, nil
}
