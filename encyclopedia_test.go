package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestEncyclopediaHTTP(t *testing.T) {
	n := newNetTest(t, false)
	request := func(method, path string) (int, string, []byte) {
		t.Helper()
		res, err := n.client.Do(n.req(method, path, "", ""))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, res.Header.Get("Content-Type"), body
	}
	status, mime, body := request(http.MethodGet, encyclopediaPath)
	if status != 200 || mime != "application/json; charset=utf-8" {
		t.Fatalf("public encyclopedia: %d %q", status, mime)
	}
	doc := encyclopediaData()
	expected, err := json.Marshal(doc)
	if err != nil || !bytes.Equal(expected, body) {
		t.Fatalf("HTTP and export data differ: %v", err)
	}
	if doc.Version != appVersion || len(doc.Modes) != 2 || doc.Modes[0].ID != "control" || doc.Modes[1].ID != "elimination" {
		t.Fatal("server version or active modes differ")
	}
	status, _, lore := request(http.MethodGet, "/lore.js")
	if status != 200 || !bytes.Contains(lore, []byte("VERSION='"+appVersion+"'")) {
		t.Fatal("embedded gameplay version and encyclopedia do not match")
	}
	status, _, _ = request(http.MethodPost, encyclopediaPath)
	if status != 405 {
		t.Fatalf("read-only encyclopedia accepted POST: %d", status)
	}
	status, _, _ = request(http.MethodGet, "/api/rules")
	if status != 200 {
		t.Fatalf("old rules route stopped working: %d", status)
	}
}
