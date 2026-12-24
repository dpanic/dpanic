// Command skyline draws the last year of GitHub contributions as a row of
// isometric towers, one file per color theme.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const query = `query($login: String!) {
  user(login: $login) { contributionsCollection { contributionCalendar {
    weeks { contributionDays { date weekday contributionCount } }
  } } }
}`

type day struct {
	Date    string `json:"date"`
	Weekday int    `json:"weekday"`
	Count   int    `json:"contributionCount"`
}

type week struct {
	Days []day `json:"contributionDays"`
}

// face holds the colors of a tower's top, left and right side.
type face struct{ top, left, right string }

type theme struct {
	ground, label string
	levels        [4]face
}

var themes = map[string]theme{
	"dark": {
		ground: "rgba(145,152,161,0.16)", label: "#9198a1",
		levels: [4]face{
			{"#0b5c73", "#07414f", "#094d60"},
			{"#0085a8", "#005c75", "#00708e"},
			{"#00add8", "#007a99", "#0093b8"},
			{"#7fe3fa", "#1a9fc0", "#43c5e4"},
		},
	},
	"light": {
		ground: "rgba(129,139,152,0.18)", label: "#59636e",
		levels: [4]face{
			{"#b5e8f5", "#86cbdd", "#9ddaea"},
			{"#5ccbe6", "#37a3be", "#48b7d3"},
			{"#00add8", "#007a99", "#0093b8"},
			{"#00728f", "#00475a", "#005c74"},
		},
	},
}

// Projection: a week moves right and slightly down, a day left and down.
const (
	weekX, weekY = 15.0, 1.5
	dayX, dayY   = -6.0, 6.0
	gap          = 0.86 // share of a cell the tile covers
	maxHeight    = 118.0
	originX      = 46.0
	width        = 846
	margin       = 6.0
)

func fetch(ctx context.Context, login, token string) ([]week, error) {
	body, err := json.Marshal(map[string]any{"query": query, "variables": map[string]string{"login": login}})
	if err != nil {
		return nil, fmt.Errorf("encode query: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.github.com/graphql", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query GitHub: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("query GitHub: status %s", res.Status)
	}
	var out struct {
		Data struct {
			User struct {
				Collection struct {
					Calendar struct {
						Weeks []week `json:"weeks"`
					} `json:"contributionCalendar"`
				} `json:"contributionsCollection"`
			} `json:"user"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode answer: %w", err)
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("query GitHub: %s", out.Errors[0].Message)
	}
	weeks := out.Data.User.Collection.Calendar.Weeks
	if len(weeks) == 0 {
		return nil, errors.New("GitHub returned an empty calendar")
	}
	return weeks, nil
}

func project(w, d float64) (x, y float64) {
	return originX + w*weekX + d*dayX, w*weekY + d*dayY
}

// towerHeight takes the square root, which keeps quiet days visible next to
// the busiest one.
func towerHeight(count, peak int) (h, share float64) {
	if count == 0 {
		return 0, 0
	}
	share = math.Sqrt(float64(count) / float64(peak))
	return 3 + share*(maxHeight-3), share
}

func polygon(b *strings.Builder, fill string, pts ...float64) {
	b.WriteString(`<path fill="` + fill + `" d="M`)
	for i := 0; i < len(pts); i += 2 {
		if i > 0 {
			b.WriteByte('L')
		}
		fmt.Fprintf(b, "%.1f %.1f", pts[i], pts[i+1])
	}
	b.WriteString("z\"/>\n")
}

func draw(weeks []week, t theme) string {
	peak := 1
	for _, w := range weeks {
		for _, d := range w.Days {
			peak = max(peak, d.Count)
		}
	}

	top := 0.0
	for i, w := range weeks {
		for _, d := range w.Days {
			_, y := project(float64(i), float64(d.Weekday))
			h, _ := towerHeight(d.Count, peak)
			top = min(top, y-h)
		}
	}
	_, bottom := project(float64(len(weeks)), 7)
	top, height := top-margin, bottom-top+30

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 %.0f %d %.0f" width="%d" height="%.0f" role="img" aria-label="Contributions in the last year">`+"\n",
		top, width, height, width, height)

	month := ""
	for i, w := range weeks {
		for _, d := range w.Days {
			wk, wd := float64(i), float64(d.Weekday)
			ax, ay := project(wk, wd)
			bx, by := project(wk+gap, wd)
			cx, cy := project(wk+gap, wd+gap)
			dx, dy := project(wk, wd+gap)
			if d.Count == 0 {
				polygon(&b, t.ground, ax, ay, bx, by, cx, cy, dx, dy)
				continue
			}
			h, share := towerHeight(d.Count, peak)
			f := t.levels[min(int(share*4), 3)]
			polygon(&b, f.left, dx, dy-h, cx, cy-h, cx, cy, dx, dy)
			polygon(&b, f.right, bx, by-h, cx, cy-h, cx, cy, bx, by)
			polygon(&b, f.top, ax, ay-h, bx, by-h, cx, cy-h, dx, dy-h)
		}
		if len(w.Days) == 0 {
			continue
		}
		first, err := time.Parse(time.DateOnly, w.Days[0].Date)
		if err != nil {
			continue
		}
		if m := first.Format("Jan"); m != month && first.Day() <= 7 && i < len(weeks)-2 {
			x, y := project(float64(i), 7)
			fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="%s" font-family="-apple-system,BlinkMacSystemFont,'Segoe UI','Noto Sans',Helvetica,Arial,sans-serif" font-size="20">%s</text>`+"\n",
				x-8, y+22, t.label, m)
			month = m
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func run() error {
	login := flag.String("user", "dpanic", "GitHub login")
	dir := flag.String("out", ".", "directory for the drawings")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	weeks, err := fetch(ctx, *login, os.Getenv("GITHUB_TOKEN"))
	if err != nil {
		return err
	}
	for name, t := range themes {
		path := filepath.Join(*dir, "skyline-"+name+".svg")
		if err := os.WriteFile(path, []byte(draw(weeks, t)), 0o644); err != nil {
			return fmt.Errorf("write drawing: %w", err)
		}
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
