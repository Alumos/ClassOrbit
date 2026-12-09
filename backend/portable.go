package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// The Windows package ships this file beside ClassOrbit.exe so teachers can
// change the port or account bootstrap without touching system variables.
const portableConfigName = "classorbit.env"

// Set once a portable config was loaded; relative paths are then anchored to
// the executable instead of whatever working directory launched it.
var portableRoot string

func executableDir() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Dir(path)
}

// loadPortableConfig applies KEY=VALUE lines from classorbit.env beside the
// executable. Variables already present in the environment always win, so
// Docker and service managers keep full control.
func loadPortableConfig() (string, error) {
	dir := executableDir()
	if dir == "" {
		return "", nil
	}
	path := filepath.Join(dir, portableConfigName)
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	values, err := parseEnvFile(bufio.NewScanner(file))
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	for key, value := range values {
		if current, ok := os.LookupEnv(key); ok && current != "" {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return "", err
		}
	}
	portableRoot = dir
	return path, nil
}

func parseEnvFile(scanner *bufio.Scanner) (map[string]string, error) {
	values := map[string]string{}
	for line := 1; scanner.Scan(); line++ {
		text := scanner.Text()
		if line == 1 {
			text = strings.TrimPrefix(text, "\uFEFF") // Notepad may save a BOM.
		}
		text = strings.TrimSpace(text)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		key, value, found := strings.Cut(text, "=")
		key = strings.TrimSpace(key)
		if !found || !validEnvKey(key) {
			return nil, fmt.Errorf("第 %d 行格式应为 名称=值", line)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		values[key] = value
	}
	return values, scanner.Err()
}

func validEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

// listenAddr combines the teacher-friendly PORT and LAN_ACCESS settings with
// ADDR. ADDR alone keeps its full meaning; PORT replaces only its port, and
// without ADDR the host follows LAN_ACCESS (all interfaces or loopback only).
func listenAddr() (string, error) {
	addr := os.Getenv("ADDR")
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		if addr == "" {
			return "127.0.0.1:8080", nil
		}
		return addr, nil
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return "", fmt.Errorf("PORT=%s 无效，请填写 1-65535 之间的数字", port)
	}
	host := "127.0.0.1"
	if env("LAN_ACCESS", "false") == "true" {
		host = "0.0.0.0"
	}
	if addr != "" {
		parsed, _, err := net.SplitHostPort(addr)
		if err != nil {
			return "", fmt.Errorf("ADDR=%s 无效：%w", addr, err)
		}
		host = parsed
	}
	return net.JoinHostPort(host, port), nil
}

func appPath(path string) string {
	if portableRoot == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(portableRoot, path)
}

// frontendFS prefers an explicit PUBLIC_DIR, then the UI compiled into the
// executable (Windows package), then the development build output.
func frontendFS() (fs.FS, string) {
	if dir := os.Getenv("PUBLIC_DIR"); dir != "" {
		dir = appPath(dir)
		return os.DirFS(dir), dir
	}
	if embedded := embeddedFrontend(); embedded != nil {
		return embedded, "内置前端"
	}
	return os.DirFS("frontend/dist"), "frontend/dist"
}
