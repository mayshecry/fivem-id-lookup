package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"net/http"
	"sync"
	"time"
	"strconv"
	"os/signal"
	"strings"
	"syscall"

	"github.com/bwmarrin/discordgo"
)

type Config struct {
	BotToken   string `json:"bot_token"`
	DBUser     string `json:"db_user"`
	DBPassword string `json:"db_password"`
	DBHost     string `json:"db_host"`
	DBPort     string `json:"db_port"`
	DBName     string `json:"db_name"`
	OutputMode string `json:"output_mode"`
}

var db *sql.DB
var globalConfig *Config
const Credits = "Made by @heavenzone (mayshecry) on GitHub"

var (
	ipCache      = make(map[string]string)
	ipCacheMutex sync.RWMutex
	httpClient   = &http.Client{Timeout: 5 * time.Second}
)

func steamHexToID64(hexID string) string {
	cleanHex := strings.TrimPrefix(hexID, "steam:")
	u, err := strconv.ParseUint(cleanHex, 16, 64)
	if err != nil { return "N/A" }
	return fmt.Sprintf("https://steamcommunity.com/profiles/%d", u)
}

func getIPInfo(ip string) string {
	if ip == "N/A" || ip == "" || net.ParseIP(ip) == nil {
		return "Unknown Location"
	}

	ipCacheMutex.RLock()
	if val, ok := ipCache[ip]; ok {
		ipCacheMutex.RUnlock()
		return val
	}
	ipCacheMutex.RUnlock()

	resp, err := httpClient.Get("http://ip-api.com/json/" + ip)
	if err != nil { return "Location Unavailable" }
	defer resp.Body.Close()

	var info struct {
		City    string `json:"city"`
		Country string `json:"country"`
		Status  string `json:"status"`
	}
	json.NewDecoder(resp.Body).Decode(&info)
	if info.Status != "success" {
		return "Unknown Location"
	}

	location := fmt.Sprintf("%s, %s", info.City, info.Country)

	ipCacheMutex.Lock()
	ipCache[ip] = location
	ipCacheMutex.Unlock()

	return location
}

func loadConfig(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var cfg Config
	err = json.NewDecoder(file).Decode(&cfg)
	if cfg.OutputMode == "" {
		cfg.OutputMode = "auto"
	}
	return &cfg, err
}

func main() {
	var err error
	globalConfig, err = loadConfig("config.json")
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s", globalConfig.DBUser, globalConfig.DBPassword, globalConfig.DBHost, globalConfig.DBPort, globalConfig.DBName)
	db, err = InitDB(dsn)
	if err != nil {
		log.Fatalf("Failed to init DB: %v", err)
	}

	log.Println("Loading data from ./data/...")
	if err := LoadData(db); err != nil {
		log.Printf("Error loading data: %v", err)
	}

	dg, err := discordgo.New("Bot " + globalConfig.BotToken)
	if err != nil {
		log.Fatalf("Error creating Discord session: %v", err)
	}

	dg.AddHandler(messageCreate)
	dg.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentsDirectMessages | discordgo.IntentMessageContent

	err = dg.Open()
	if err != nil {
		log.Fatalf("Error opening connection: %v", err)
	}

	log.Println("Bot is now running. Credits: " + Credits)
	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	<-sc

	dg.Close()
}

func messageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author.ID == s.State.User.ID {
		return
	}

	if strings.HasPrefix(m.Content, ".s ") {
		query := strings.TrimSpace(strings.TrimPrefix(m.Content, ".s "))
		s.MessageReactionAdd(m.ChannelID, m.ID, "🔍")

		results, err := Search(db, query)
		if err != nil {
			log.Printf("[DB ERROR] Search failed for '%s': %v", query, err)
			s.ChannelMessageSend(m.ChannelID, "❌ **Database Error.** Please check bot console logs.")
			return
		}

		if len(results) == 0 {
			s.ChannelMessageSend(m.ChannelID, "No results found for: "+query)
			return
		}

		useFile := globalConfig.OutputMode == "file" || (globalConfig.OutputMode == "auto" && len(results) > 5)

		if useFile {
			fileName := fmt.Sprintf("results_%s.txt", m.Author.ID)
			var sb strings.Builder
			sb.WriteString("====================================\n")
			sb.WriteString("       FIVEM IDENTITY LOOKUP        \n")
			sb.WriteString("====================================\n")
			sb.WriteString(fmt.Sprintf("Query: %s\n", query))
			sb.WriteString(fmt.Sprintf("Time:  %s\n", time.Now().Format(time.RFC822)))
			sb.WriteString(Credits + "\n")
			sb.WriteString("------------------------------------\n\n")

			for _, r := range results {
				sb.WriteString(fmt.Sprintf("[Record Found]\n"))
				sb.WriteString(fmt.Sprintf(" > Discord: %s\n", r.DiscordID))
				sb.WriteString(fmt.Sprintf(" > Steam:   %s\n", r.SteamID))
				sb.WriteString(fmt.Sprintf(" > IP:      %s (%s)\n", r.IP, getIPInfo(r.IP)))
				sb.WriteString(fmt.Sprintf(" > Raw:     %s\n\n", r.FullData))
			}

			os.WriteFile(fileName, []byte(sb.String()), 0644)
			f, err := os.Open(fileName)
			if err == nil {
				s.ChannelFileSendWithMessage(m.ChannelID, fmt.Sprintf("✅ Found **%d** results. Logs attached below:", len(results)), fileName, f)
				f.Close()
				os.Remove(fileName)
			}
		} else {
			mainEmbed := &discordgo.MessageEmbed{
				Title:       "🔍 Search Results for: " + query,
				Description: fmt.Sprintf("Found %d records in the database.", len(results)),
				Color:       0x5865F2,
				Footer:      &discordgo.MessageEmbedFooter{Text: Credits},
				Timestamp:   time.Now().Format(time.RFC3339),
			}

			if len(results) == 1 {
				r := results[0]
				mainEmbed.Title = "👤 Identity Found"
				if r.DiscordID != "N/A" {
					if u, err := s.User(r.DiscordID); err == nil {
						mainEmbed.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u.AvatarURL("128")}
					}
				}
			}

			for _, r := range results {
				discordVal := "Not Found"
				steamUrl := steamHexToID64(r.SteamID)

				if r.DiscordID != "N/A" {
					discordVal = fmt.Sprintf("<@%s>\n`%s`", r.DiscordID, r.DiscordID)
				}
				if steamUrl != "N/A" {
					steamUrl = fmt.Sprintf("Profile Link\n`%s`", steamUrl, r.SteamID)
				} else {
					steamUrl = "`" + r.SteamID + "`"
				}

				mainEmbed.Fields = append(mainEmbed.Fields, &discordgo.MessageEmbedField{
					Name:  "🆔 Log Entry",
					Value: fmt.Sprintf("**Discord:** %s\n**Steam:** %s\n**IP:** `%s` (%s)", discordVal, steamUrl, r.IP, getIPInfo(r.IP)),
					Inline: false,
				})
			}
			s.ChannelMessageSendEmbed(m.ChannelID, mainEmbed)
		}
	}
}
