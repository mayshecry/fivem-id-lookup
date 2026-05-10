package main

import (
	"database/sql"
	_ "github.com/go-sql-driver/mysql"
)

type SearchResult struct {
	DiscordID string
	SteamID   string
	IP        string
	FullData  string
}

func InitDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	query := `
	CREATE TABLE IF NOT EXISTS lookup_index (
		discord_id VARCHAR(255),
		steam_id VARCHAR(255),
		ip VARCHAR(255),
		full_data TEXT,
		FULLTEXT(full_data)
	) ENGINE=InnoDB;`

	_, err = db.Exec(query)
	if err != nil {
		return nil, err
	}

	return db, nil
}

func Search(db *sql.DB, query string) ([]SearchResult, error) {
	sqlQuery := "SELECT COALESCE(discord_id, 'N/A'), COALESCE(steam_id, 'N/A'), COALESCE(ip, 'N/A'), full_data FROM lookup_index WHERE MATCH(full_data) AGAINST(? IN BOOLEAN MODE) LIMIT 15"
	rows, err := db.Query(sqlQuery, query)
	if err != nil {
		sqlFallback := "SELECT COALESCE(discord_id, 'N/A'), COALESCE(steam_id, 'N/A'), COALESCE(ip, 'N/A'), full_data FROM lookup_index WHERE full_data LIKE ? LIMIT 15"
		rows, err = db.Query(sqlFallback, "%"+query+"%")
		if err != nil {
			return nil, err
		}
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		if err := rows.Scan(&r.DiscordID, &r.SteamID, &r.IP, &r.FullData); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

func InsertRow(db *sql.DB, discordID, steamID, ip, fullData string) error {
	_, err := db.Exec("INSERT INTO lookup_index (discord_id, steam_id, ip, full_data) VALUES (?, ?, ?, ?)",
		discordID, steamID, ip, fullData)
	return err
}