package appupdate

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t *testing.T, extra string) (Manifest, []byte) {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		w.Write(append([]byte("MZ"), bytes.Repeat([]byte{7}, 80)...))
	}
	if extra != "" {
		w, _ := z.Create(extra)
		w.Write([]byte("bad"))
	}
	z.Close()
	h := sha256.Sum256(b.Bytes())
	return Manifest{"1.4.0", int64(b.Len()), hex.EncodeToString(h[:]), 2, "test"}, b.Bytes()
}
func server(t *testing.T, m Manifest, b []byte) Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/updates/latest.json":
			json.NewEncoder(w).Encode(m)
		case "/releases/v1.4.0/part-000":
			w.Write(b[:len(b)/2])
		case "/releases/v1.4.0/part-001":
			w.Write(b[len(b)/2:])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return Client{s.URL + "/", s.Client()}
}
func TestInstallAndRollback(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "rollback"}[failure], func(t *testing.T) {
			d := t.TempDir()
			for _, name := range files {
				os.WriteFile(filepath.Join(d, name), []byte("old:"+name), 0600)
			}
			os.Mkdir(filepath.Join(d, "data"), 0700)
			os.WriteFile(filepath.Join(d, "data", "owned-roster.json"), []byte("private"), 0600)
			m, b := fixture(t, "")
			c := server(t, m, b)
			got, e := c.Check()
			if e != nil || got.Version != m.Version {
				t.Fatal(got, e)
			}
			stage, e := Prepare(c, got, d, filepath.Join(d, files[0]))
			if e != nil {
				t.Fatal(e)
			}
			if failure {
				os.Remove(filepath.Join(d, files[1]))
			}
			backup, e := Apply(stage)
			if (e != nil) != failure {
				t.Fatal(e)
			}
			old, e := os.ReadFile(filepath.Join(d, files[0]))
			if e != nil {
				t.Fatal(e)
			}
			if failure && string(old) != "old:"+files[0] {
				t.Fatal("rollback failed")
			}
			if !failure {
				if string(old[:2]) != "MZ" {
					t.Fatal("not installed")
				}
				saved, _ := os.ReadFile(filepath.Join(backup, files[0]))
				if string(saved) != "old:"+files[0] {
					t.Fatal("backup missing")
				}
			}
			private, _ := os.ReadFile(filepath.Join(d, "data", "owned-roster.json"))
			if string(private) != "private" {
				t.Fatal("roster overwritten")
			}
		})
	}
}
func TestCorruptionAndPaths(t *testing.T) {
	m, b := fixture(t, "")
	b[0] ^= 1
	if _, e := server(t, m, b).Download(m); e == nil {
		t.Fatal("corrupt payload accepted")
	}
	m, b = fixture(t, "../private")
	if e := unpack(m, b, t.TempDir()); e == nil {
		t.Fatal("unexpected archive accepted")
	}
	if Newer("1.2.99", Current) || Newer("1.3.0", Current) || Newer("../x", Current) || !Newer("2.0.0", Current) {
		t.Fatal("version comparison")
	}
	m.Version = "../evil"
	if e := m.Validate(); e == nil {
		t.Fatal("path accepted")
	}
}
