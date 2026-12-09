package main

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestParseEnvFileHandlesNotepadBOMQuotesAndComments(t *testing.T) {
	input := "\uFEFF# 注释\nADDR=0.0.0.0:9090\n\nTEACHER_USERNAME = \"老师\"\nCHAT_ORIGIN='http://x'\n"
	values, err := parseEnvFile(bufio.NewScanner(strings.NewReader(input)))
	if err != nil {
		t.Fatal(err)
	}
	if values["ADDR"] != "0.0.0.0:9090" || values["TEACHER_USERNAME"] != "老师" || values["CHAT_ORIGIN"] != "http://x" || len(values) != 3 {
		t.Fatalf("values = %#v", values)
	}
	if _, err := parseEnvFile(bufio.NewScanner(strings.NewReader("not a pair\n"))); err == nil {
		t.Fatal("malformed line accepted")
	}
}

// Simulates `docker cp` of a running container: the newest commits are still
// only in the WAL file next to the legacy-named database.
func TestImportDirectoryWithWALReplacesLegacyDatabase(t *testing.T) {
	exported := t.TempDir()
	source, err := openStore(filepath.Join(exported, "classpoint.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.createClass(classInput{Grade: "四", ClassNo: "3"}); err != nil {
		t.Fatal(err)
	}
	copied := t.TempDir()
	for _, name := range []string{"classpoint.db", "classpoint.db-wal"} {
		if err := copyFile(filepath.Join(exported, name), filepath.Join(copied, name)); err != nil {
			t.Fatal(err)
		}
	}
	_ = source.Close()

	dataDir := t.TempDir()
	existing, err := openStore(filepath.Join(dataDir, "classpoint.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := existing.createClass(classInput{Grade: "一", ClassNo: "1"}); err != nil {
		t.Fatal(err)
	}
	_ = existing.Close()

	result, err := importDatabase(copied, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := databasePath(dataDir); got != filepath.Join(dataDir, "classorbit.db") {
		t.Fatalf("live database = %s", got)
	}
	if _, err := os.Stat(filepath.Join(result.Previous, "classpoint.db")); err != nil {
		t.Fatalf("previous database not kept: %v", err)
	}
	imported, err := openStore(databasePath(dataDir))
	if err != nil {
		t.Fatal(err)
	}
	defer imported.Close()
	classes, err := imported.classes(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) != 1 || classes[0].Grade != "四" {
		t.Fatalf("imported classes = %#v", classes)
	}
}

func TestImportRejectsForeignFileAndKeepsLiveData(t *testing.T) {
	dataDir := t.TempDir()
	live, err := openStore(filepath.Join(dataDir, "classorbit.db"))
	if err != nil {
		t.Fatal(err)
	}
	_ = live.Close()
	foreign := filepath.Join(t.TempDir(), "notes.db")
	if err := os.WriteFile(foreign, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := importDatabase(foreign, dataDir); err == nil {
		t.Fatal("foreign file imported")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "classorbit.db")); err != nil {
		t.Fatalf("live database disturbed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "backups")); !os.IsNotExist(err) {
		t.Fatalf("rejected import moved live data: %v", err)
	}
}

func TestExportThenImportRoundTrip(t *testing.T) {
	dataDir := t.TempDir()
	live, err := openStore(filepath.Join(dataDir, "classorbit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	if _, err := live.createClass(classInput{Grade: "五", ClassNo: "2"}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATA_DIR", dataDir)
	target := filepath.Join(t.TempDir(), "export.db")
	if err := runExportCommand([]string{target}); err != nil {
		t.Fatal(err)
	}
	if _, err := importDatabase(target, t.TempDir()); err != nil {
		t.Fatalf("exported file not importable: %v", err)
	}
}

func TestAssetsAreServedGzipOnceCompressed(t *testing.T) {
	script := strings.Repeat("console.log('classorbit');\n", 200)
	s := &server{db: testStore(t), public: fstest.MapFS{
		"index.html":      &fstest.MapFile{Data: []byte("<!doctype html>")},
		"assets/app-1.js": &fstest.MapFile{Data: []byte(script)},
	}}
	registerStaticMIMETypes()
	mux := http.NewServeMux()
	s.routes(mux)
	request := httptest.NewRequest(http.MethodGet, "/assets/app-1.js", nil)
	request.Header.Set("Accept-Encoding", "br, gzip;q=0.8")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Header().Get("Content-Encoding") != "gzip" || response.Body.Len() >= len(script)/2 {
		t.Fatalf("encoding=%q size=%d", response.Header().Get("Content-Encoding"), response.Body.Len())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Fatalf("content type = %q", got)
	}
	request = httptest.NewRequest(http.MethodGet, "/assets/app-1.js", nil)
	request.Header.Set("Accept-Encoding", "gzip;q=0")
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Header().Get("Content-Encoding") != "" || response.Body.String() != script {
		t.Fatal("client refusing gzip received compressed body")
	}
}

func TestListenAddrCombinesPortLANAccessAndAddr(t *testing.T) {
	cases := []struct{ addr, port, lan, want string }{
		{"", "", "", "127.0.0.1:8080"},
		{"0.0.0.0:8080", "", "", "0.0.0.0:8080"},
		{"", "9000", "true", "0.0.0.0:9000"},
		{"", "9000", "false", "127.0.0.1:9000"},
		{"192.168.1.5:8080", "9000", "true", "192.168.1.5:9000"},
	}
	for _, item := range cases {
		t.Setenv("ADDR", item.addr)
		t.Setenv("PORT", item.port)
		t.Setenv("LAN_ACCESS", item.lan)
		if got, err := listenAddr(); err != nil || got != item.want {
			t.Fatalf("%+v: got %q, %v", item, got, err)
		}
	}
	t.Setenv("ADDR", "")
	for _, port := range []string{"0", "65536", "80a"} {
		t.Setenv("PORT", port)
		if _, err := listenAddr(); err == nil {
			t.Fatalf("PORT=%s accepted", port)
		}
	}
}
