package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

type Entry struct {
	GHToken string `json:"gh_token"`
	Repo    string `json:"repo"`
}

type Config struct {
	GHToken string  `json:"gh_token"`
	Repos   []Entry `json:"repos"`
}

type Commit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

const (
	colorReset  = "\033[0m"
	colorBold   = "\033[1m"
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
	colorGray   = "\033[90m"
)

func LoadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer f.Close()

	var config Config
	if err := json.NewDecoder(f).Decode(&config); err != nil {
		return Config{}, err
	}
	return config, nil
}

func FetchLastCommit(token, repoURL string) (string, time.Time, error) {
	s := strings.TrimPrefix(repoURL, "https://github.com/")
	url := "https://api.github.com/repos/" + s + "/commits?per_page=1"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()

	var commits []Commit
	if err := json.NewDecoder(resp.Body).Decode(&commits); err != nil {
		return "", time.Time{}, err
	}
	if len(commits) == 0 {
		return "", time.Time{}, fmt.Errorf("no commits found")
	}

	c := commits[0]
	return c.SHA[:7], c.Commit.Committer.Date, nil
}

func RepoColumnWidth(repos []Entry) int {
	w := len("REPOSITORY")
	for _, e := range repos {
		if len(e.Repo) > w {
			w = len(e.Repo)
		}
	}
	return w
}

func colored(color, s string) string {
	return color + s + colorReset
}

func cell(s string, width int) string {
	if len(s) < width {
		return s + strings.Repeat(" ", width-len(s))
	}
	return s
}

func PrintHeader(repoWidth int) {
	sep := "  "
	fmt.Println(
		colored(colorBold+colorCyan, cell("REPOSITORY", repoWidth)) + sep +
			colored(colorBold+colorCyan, cell("COMMIT", 7)) + sep +
			colored(colorBold+colorCyan, cell("DATE", 25)) + sep +
			colored(colorBold+colorCyan, "OK"),
	)
	fmt.Println(colored(colorGray, strings.Repeat("─", repoWidth+2+7+2+25+2+2)))
}

func ParseRefTime(dateFlag string) (time.Time, error) {
	now := time.Now()
	if dateFlag == "" {
		return now, nil
	}
	parsed, err := time.Parse("2006-01-02", dateFlag)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q, expected YYYY-MM-DD", dateFlag)
	}
	return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), now.Hour(), now.Minute(), now.Second(), 0, now.Location()), nil
}

func Freshness(date, ref time.Time) (string, string) {
	if ref.Sub(date) > 24*time.Hour {
		return "✗", colorRed
	}
	return "✓", colorGreen
}

func PrintRow(repoWidth int, repo, hash string, date, ref time.Time) {
	mark, markColor := Freshness(date, ref)
	sep := "  "
	fmt.Println(
		colored(colorCyan, cell(repo, repoWidth)) + sep +
			colored(colorGreen, cell(hash, 7)) + sep +
			colored(colorYellow, cell(date.Format("2006-01-02 15:04:05 MST"), 25)) + sep +
			colored(markColor, mark),
	)
}

func PrintError(format string, args ...any) {
	fmt.Fprintf(os.Stderr, colorRed+format+colorReset+"\n", args...)
}

func main() {
	var dateFlag string
	var configFlag string
	flag.StringVar(&dateFlag, "date", "", "reference date YYYY-MM-DD (default: today)")
	flag.StringVar(&dateFlag, "d", "", "reference date YYYY-MM-DD (default: today)")
	flag.StringVar(&configFlag, "config", "musage.json", "path to config file")
	flag.StringVar(&configFlag, "c", "musage.json", "path to config file")
	flag.Parse()

	ref, err := ParseRefTime(dateFlag)
	if err != nil {
		PrintError("%v", err)
		os.Exit(1)
	}

	config, err := LoadConfig(configFlag)
	if err != nil {
		PrintError("error loading musage.json: %v", err)
		os.Exit(1)
	}

	repoWidth := RepoColumnWidth(config.Repos)
	PrintHeader(repoWidth)

	for _, e := range config.Repos {
		token := config.GHToken
		if e.GHToken != "" {
			token = e.GHToken
		}

		hash, date, err := FetchLastCommit(token, e.Repo)
		if err != nil {
			PrintError("error fetching %s: %v", e.Repo, err)
			continue
		}

		PrintRow(repoWidth, e.Repo, hash, date, ref)
	}
}
