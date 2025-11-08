package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

/* ===== Типы ===== */

type Event struct {
	Type      string    `json:"type"`
	Repo      struct{ Name string `json:"name"` } `json:"repo"`
	CreatedAt time.Time `json:"created_at"`
	Payload   json.RawMessage `json:"payload"`
}

type PushPayload struct {
	Size int `json:"size"`
}
type IssuesPayload struct {
	Action string `json:"action"`
	Issue  struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	} `json:"issue"`
}
type PRPayload struct {
	Action      string `json:"action"`
	PullRequest struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
	} `json:"pull_request"`
}
type WatchPayload struct {
	Action string `json:"action"`
}

/* ===== HTTP к GitHub ===== */

func fetchEvents(user string) ([]Event, http.Header, error) {
	url := "https://api.github.com/users/" + user + "/events"
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "github-activity-cli")
	if tok := os.Getenv("GITHUB_TOKEN"); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return nil, resp.Header, errors.New("user not found")
	}
	if resp.StatusCode >= 400 {
		return nil, resp.Header, fmt.Errorf("api error: %s", resp.Status)
	}

	var events []Event
	if err := json.NewDecoder(resp.Body).Decode(&events); err != nil {
		return nil, resp.Header, err
	}
	return events, resp.Header, nil
}

/* ===== Форматирование ===== */

func formatEvent(e Event) string {
	repo := e.Repo.Name
	switch e.Type {
	case "PushEvent":
		var p PushPayload
		_ = json.Unmarshal(e.Payload, &p)
		return fmt.Sprintf("Pushed %d commits to %s", p.Size, repo)
	case "IssuesEvent":
		var p IssuesPayload
		_ = json.Unmarshal(e.Payload, &p)
		return fmt.Sprintf("%s issue #%d \"%s\" in %s", capFirst(p.Action), p.Issue.Number, p.Issue.Title, repo)
	case "PullRequestEvent":
		var p PRPayload
		_ = json.Unmarshal(e.Payload, &p)
		return fmt.Sprintf("%s PR #%d \"%s\" in %s", capFirst(p.Action), p.PullRequest.Number, p.PullRequest.Title, repo)
	case "WatchEvent":
		var p WatchPayload
		_ = json.Unmarshal(e.Payload, &p)
		return fmt.Sprintf("%s %s", capFirst(p.Action), repo) // обычно "Starred <repo>"
	default:
		return fmt.Sprintf("%s on %s", e.Type, repo)
	}
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] = r[0] - 'a' + 'A'
	}
	return string(r)
}

/* ===== main ===== */

func main() {
	limit := flag.Int("limit", 15, "max items to display")
	raw := flag.Bool("raw", false, "print raw JSON")
	flag.Parse()

	if flag.NArg() < 1 {
		fmt.Println("usage: go run main.go <username> [-limit N] [-raw]")
		os.Exit(2)
	}
	user := flag.Arg(0)

	events, hdr, err := fetchEvents(user)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

	if *raw {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(events)
		return
	}

	n := *limit
	if n > len(events) {
		n = len(events)
	}
	for i := 0; i < n; i++ {
		fmt.Println(formatEvent(events[i]))
	}

	if hdr.Get("X-RateLimit-Remaining") == "0" {
		fmt.Fprintln(os.Stderr, "\nNote: You hit the GitHub rate limit. Set GITHUB_TOKEN to increase it.")
	}
}
