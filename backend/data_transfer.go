package main

import (
	"bufio"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const commandUsage = `用法：
  ClassOrbit                     启动服务
  ClassOrbit import <备份或目录>  导入数据（来自 Docker 导出、后台下载的备份或 data 目录）
  ClassOrbit export [目标文件]    导出当前数据为一致性备份（服务运行中也可执行）
  ClassOrbit --version           显示版本`

func runCommand(name string, args []string) int {
	var err error
	switch name {
	case "import":
		err = runImportCommand(args)
	case "export":
		err = runExportCommand(args)
	case "version":
		fmt.Println(buildVersionText())
	case "help", "-h", "--help", "/?":
		fmt.Println(commandUsage)
	default:
		err = fmt.Errorf("未知命令 %q\n\n%s", name, commandUsage)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n失败：%v\n", err)
		pauseBeforeExit()
		return 1
	}
	pauseBeforeExit()
	return 0
}

func runImportCommand(args []string) error {
	source := strings.Join(args, " ")
	if strings.TrimSpace(source) == "" {
		fmt.Print("请把备份文件（.db）或数据目录拖到此窗口，然后按回车：")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return errors.New("未提供要导入的文件")
		}
		source = line
	}
	source = strings.Trim(strings.TrimSpace(source), `"'`)
	// Dialing loopback (rather than binding) avoids a firewall prompt on Windows.
	addr, err := listenAddr()
	if err != nil {
		return err
	}
	if _, port, err := net.SplitHostPort(addr); err == nil {
		if conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 500*time.Millisecond); err == nil {
			_ = conn.Close()
			return fmt.Errorf("端口 %s 上有服务在运行，请先关闭 ClassOrbit 窗口再导入", port)
		}
	}
	result, err := importDatabase(source, appPath(env("DATA_DIR", "data")))
	if err != nil {
		return err
	}
	fmt.Printf("\n导入完成：%s\n", result.Source)
	if result.Previous != "" {
		fmt.Printf("原有数据已移至：%s\n", result.Previous)
	}
	fmt.Println("现在可以启动 ClassOrbit，使用原教师账号重新登录。")
	return nil
}

func runExportCommand(args []string) error {
	dataDir := appPath(env("DATA_DIR", "data"))
	source := databasePath(dataDir)
	if _, err := os.Stat(source); err != nil {
		return fmt.Errorf("找不到数据库 %s", source)
	}
	target := strings.TrimSpace(strings.Join(args, " "))
	if target == "" {
		target = appPath("classorbit-export-" + time.Now().Format("20060102-150405") + ".db")
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("目标文件已存在：%s", target)
	}
	if err := (&store{path: source}).backupTo(target); err != nil {
		return err
	}
	if err := validateBackupFile(target); err != nil {
		_ = os.Remove(target)
		return fmt.Errorf("导出文件校验失败：%w", err)
	}
	absolute, _ := filepath.Abs(target)
	fmt.Printf("导出完成：%s\n", absolute)
	return nil
}

type importResult struct {
	Source   string
	Previous string
}

// importDatabase installs a ClassOrbit database into dataDir while the server
// is stopped. The source may be a backup file, a copied Docker volume, or a
// data directory whose database still carries an unmerged WAL.
func importDatabase(source, dataDir string) (importResult, error) {
	sourcePath, err := resolveImportSource(source)
	if err != nil {
		return importResult{}, err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return importResult{}, err
	}
	staging, err := os.MkdirTemp(dataDir, ".classorbit-import-")
	if err != nil {
		return importResult{}, err
	}
	defer os.RemoveAll(staging)
	stage := filepath.Join(staging, "classorbit.db")
	if err := copyFile(sourcePath, stage); err != nil {
		return importResult{}, err
	}
	if _, err := os.Stat(sourcePath + "-wal"); err == nil {
		if err := copyFile(sourcePath+"-wal", stage+"-wal"); err != nil {
			return importResult{}, err
		}
	}
	if err := prepareImportedDatabase(stage, filepath.Base(sourcePath)); err != nil {
		return importResult{}, err
	}
	previous, err := replaceLiveDatabase(stage, dataDir)
	if err != nil {
		return importResult{}, err
	}
	// Derived from the database; rebuilt on demand by the next start.
	_ = os.RemoveAll(filepath.Join(dataDir, "site-cache"))
	return importResult{Source: sourcePath, Previous: previous}, nil
}

func resolveImportSource(source string) (string, error) {
	if source == "" {
		return "", errors.New("未提供要导入的文件")
	}
	info, err := os.Stat(source)
	if err != nil {
		return "", fmt.Errorf("找不到 %s", source)
	}
	if !info.IsDir() {
		return filepath.Abs(source)
	}
	for _, candidate := range []string{"classorbit.db", "classpoint.db", filepath.Join("data", "classorbit.db"), filepath.Join("data", "classpoint.db")} {
		path := filepath.Join(source, candidate)
		if item, err := os.Stat(path); err == nil && item.Mode().IsRegular() {
			return filepath.Abs(path)
		}
	}
	return "", fmt.Errorf("目录 %s 中没有 classorbit.db 或 classpoint.db", source)
}

func prepareImportedDatabase(path, sourceName string) error {
	// A copy taken from a container that was not stopped cleanly keeps recent
	// commits in the WAL; fold them in before the read-only validation.
	raw, err := sql.Open("sqlite", sqliteFileURL(path)+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	raw.SetMaxOpenConns(1)
	_, checkpointErr := raw.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	if err := errors.Join(checkpointErr, raw.Close()); err != nil {
		return fmt.Errorf("无法读取该文件，请确认它是 ClassOrbit 数据库：%w", err)
	}
	if err := validateBackupFile(path); err != nil {
		return fmt.Errorf("无法识别该备份，请确认文件来自 ClassOrbit：%w", err)
	}
	candidate, err := openStore(path)
	if err != nil {
		return fmt.Errorf("备份数据库升级失败：%w", err)
	}
	defer candidate.Close()
	if err := candidate.validateTeachingSiteSources(); err != nil {
		return fmt.Errorf("备份中的教学网页源文件不完整或损坏：%w", err)
	}
	if err := (&server{db: candidate}).refreshTeachingSiteRegistry(); err != nil {
		return fmt.Errorf("备份中的导航数据无效：%w", err)
	}
	// Sessions belong to the old host; the teacher signs in again.
	tx, err := candidate.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`DELETE FROM teacher_sessions; DELETE FROM teacher_qr_logins; DELETE FROM student_chat_sessions;`); err == nil {
		err = addAudit(tx, "backup.import", "system", 0, "导入数据库", "来源："+sourceName)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return err
	}
	if err := candidate.checkpoint(); err != nil {
		return err
	}
	return candidate.Close()
}

// replaceLiveDatabase moves every existing database file aside instead of
// deleting it, then renames the prepared file into place. On Windows a
// running server keeps the files open, so the move fails before any change.
func replaceLiveDatabase(prepared, dataDir string) (string, error) {
	var existing []string
	for _, name := range []string{"classorbit.db", "classpoint.db"} {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if _, err := os.Stat(filepath.Join(dataDir, name+suffix)); err == nil {
				existing = append(existing, name+suffix)
			}
		}
	}
	previous := ""
	type move struct{ from, to string }
	var moved []move
	rollback := func() {
		for i := len(moved) - 1; i >= 0; i-- {
			_ = os.Rename(moved[i].to, moved[i].from)
		}
	}
	if len(existing) > 0 {
		previous = filepath.Join(dataDir, "backups", "before-import-"+time.Now().Format("20060102-150405.000"))
		if err := os.MkdirAll(previous, 0o750); err != nil {
			return "", err
		}
		for _, name := range existing {
			item := move{filepath.Join(dataDir, name), filepath.Join(previous, name)}
			if err := os.Rename(item.from, item.to); err != nil {
				rollback()
				return "", fmt.Errorf("数据库文件被占用，请先关闭 ClassOrbit 再导入：%w", err)
			}
			moved = append(moved, item)
		}
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(prepared + suffix)
	}
	if err := os.Rename(prepared, filepath.Join(dataDir, "classorbit.db")); err != nil {
		rollback()
		return "", err
	}
	return previous, nil
}

func copyFile(source, target string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	syncErr := output.Sync()
	closeErr := output.Close()
	return errors.Join(copyErr, syncErr, closeErr)
}
