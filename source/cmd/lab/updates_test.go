package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLabCatalogRoundTrip(t *testing.T) {
	oldHome, oldBundle, oldVersion, oldState := updatesHome, updatesBundle, bundleVersion, updatesState
	defer func() {
		updatesHome, updatesBundle, bundleVersion, updatesState = oldHome, oldBundle, oldVersion, oldState
	}()
	home := t.TempDir()
	dir := "../../internal/catalog/data"
	if err := InitUpdates(home, dir); err != nil {
		t.Fatal(err)
	}
	_, orig := ActiveData()
	if _, err := Updates("import", bytes.NewReader([]byte("not an archive"))); err == nil {
		t.Fatal("invalid ZIP accepted")
	}
	if _, err := Updates("enable", nil); err != nil {
		t.Fatal(err)
	}
	if err := InitUpdates(home, dir); err != nil || !updatesState.Auto {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, name := range updateFiles {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		f, err := z.Create("root/internal/catalog/data/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(append(data, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Updates("import", &buf); err != nil {
		t.Fatal(err)
	}
	if updatesState.Previous != orig || updatesState.Version == orig || updatesState.Auto {
		t.Fatal(updatesState)
	}
	if err := InitUpdates(home, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := Updates("rollback", nil); err != nil {
		t.Fatal(err)
	}
	if updatesState.Version != orig {
		t.Fatal(updatesState)
	}
}

func TestLabUpstreamZIP(t *testing.T) {
	input := os.Getenv("LAB_UPDATE_TEST_ZIP")
	if input == "" {
		t.Skip("set LAB_UPDATE_TEST_ZIP to test a downloaded ZIP")
	}
	oldHome, oldBundle, oldVersion, oldState := updatesHome, updatesBundle, bundleVersion, updatesState
	defer func() {
		updatesHome, updatesBundle, bundleVersion, updatesState = oldHome, oldBundle, oldVersion, oldState
	}()
	if err := InitUpdates(t.TempDir(), "../../internal/catalog/data"); err != nil {
		t.Fatal(err)
	}
	zipfile, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer zipfile.Close()
	r, err := Updates("import", zipfile)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", r)
}
