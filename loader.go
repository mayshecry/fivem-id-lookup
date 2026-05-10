package main

import (
	"bufio"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
)

func LoadData(db *sql.DB) error {
	dataPath := "./data/"
	return filepath.Walk(dataPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() { return err }
		if strings.HasSuffix(path, ".txt") || strings.HasSuffix(path, ".sql") {
			return loadFile(db, path)
		}
		return nil
	})
}

func loadFile(db *sql.DB, path string) error {
	file, err := os.Open(path)
	if err != nil { return err }
	defer file.Close()

	tx, err := db.Begin()
	if err != nil { return err }

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || !strings.Contains(line, "(") || !strings.Contains(line, ")") {
			continue
		}

		start := strings.Index(line, "(")
		end := strings.LastIndex(line, ")")
		content := line[start+1 : end]

		parts := strings.Split(content, ",")
		var discord, steam, ip string
		for _, p := range parts {
			p = strings.TrimSpace(p)
			p = strings.Trim(p, "'")

			if strings.HasPrefix(p, "discord:") {
				discord = strings.TrimPrefix(p, "discord:")
			} else if strings.HasPrefix(p, "steam:") {
				steam = p
			} else if strings.HasPrefix(p, "ip:") {
				ip = strings.TrimPrefix(p, "ip:")
			}
		}
		if discord == "" { discord = "N/A" }
		if steam == "" { steam = "N/A" }
		if ip == "" { ip = "N/A" }

		_, _ = tx.Exec("INSERT INTO lookup_index (discord_id, steam_id, ip, full_data) VALUES (?, ?, ?, ?)",
			discord, steam, ip, line)
	}
	return tx.Commit()
}
