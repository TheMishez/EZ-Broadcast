package main

// Goal bars: a sub goal and a donation goal, counted from every platform at
// once. Progress is kept in goals.json next to ez-chat.json.

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/TheMishez/EZ-Broadcast/ez-chat/chat"
)

// GoalConfig is one goal's title and target ("" / 0 = the defaults).
type GoalConfig struct {
	Title  string  `json:"title"`
	Target float64 `json:"target"`
}

// Goal is what the goal bar shows.
type Goal struct {
	Title   string  `json:"title"`
	Current float64 `json:"current"`
	Target  float64 `json:"target"`
}

var goalTypes = []string{"subs", "donations"}

func (a *App) goalsPath() string { return filepath.Join(filepath.Dir(a.cfgPath), "goals.json") }

func (a *App) loadGoals() {
	a.goalMu.Lock()
	defer a.goalMu.Unlock()
	a.progress = map[string]float64{}
	if b, err := os.ReadFile(a.goalsPath()); err == nil {
		_ = json.Unmarshal(b, &a.progress)
	}
}

// saveGoalsLocked writes progress; goalMu must be held.
func (a *App) saveGoalsLocked() {
	b, _ := json.Marshal(a.progress)
	if err := os.WriteFile(a.goalsPath(), b, 0o644); err != nil {
		log.Printf("goals: %v", err)
	}
}

func (a *App) goals() map[string]Goal {
	cfg := a.config().Goals
	a.goalMu.Lock()
	defer a.goalMu.Unlock()
	pick := func(c GoalConfig, title string, target float64) GoalConfig {
		if strings.TrimSpace(c.Title) == "" {
			c.Title = title
		}
		if c.Target <= 0 {
			c.Target = target
		}
		return c
	}
	s := pick(cfg.Subs, "Sub goal", 10)
	d := pick(cfg.Donations, "Donation goal", 100)
	return map[string]Goal{
		"subs":      {Title: s.Title, Target: s.Target, Current: a.progress["subs"]},
		"donations": {Title: d.Title, Target: d.Target, Current: a.progress["donations"]},
	}
}

// countGoal adds a published event to the goals: new subs and memberships count
// 1, gifted subs count each sub, and donations add their amount.
func (a *App) countGoal(m chat.Message) {
	var typ string
	var add float64
	switch m.Alert {
	case "sub":
		typ, add = "subs", 1
	case "gift":
		if m.Platform == "tiktok" {
			return // TikTok gifts aren't subs, and their coin value isn't known
		}
		typ, add = "subs", math.Max(1, float64(m.Count))
	case "donation":
		v, ok := donationValue(m.Amount)
		if !ok {
			return
		}
		typ, add = "donations", v
	default:
		return
	}
	a.goalMu.Lock()
	if a.progress == nil {
		a.progress = map[string]float64{}
	}
	a.progress[typ] = math.Round((a.progress[typ]+add)*100) / 100
	a.saveGoalsLocked()
	a.goalMu.Unlock()
	a.hub.Broadcast(chat.Event{Type: "goals"})
}

var number = regexp.MustCompile(`\d[\d.,]*`)

// donationValue reads an amount like "$5.00", "CA$10", "5,00 €" or "100 bits"
// (bits count as a cent each). Currencies aren't converted: "€5" adds 5.
func donationValue(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	num := number.FindString(s)
	if num == "" {
		return 0, false
	}
	// "1,234.56" -> 1234.56; "5,00" (comma decimal) -> 5.00
	if i := strings.LastIndex(num, ","); i >= 0 && !strings.Contains(num, ".") && len(num)-i-1 == 2 {
		num = num[:i] + "." + num[i+1:]
	}
	num = strings.ReplaceAll(num, ",", "")
	v, err := strconv.ParseFloat(strings.TrimRight(num, "."), 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	if strings.Contains(s, "bit") {
		v /= 100
	}
	return v, true
}

func addGoalRoutes(mux *http.ServeMux, app *App) {
	mux.HandleFunc("GET /api/goals", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(app.goals())
	})
	// Set a goal's progress by hand (settings: "Current", or Reset = 0).
	mux.HandleFunc("POST /api/goals/{type}", func(w http.ResponseWriter, r *http.Request) {
		typ := r.PathValue("type")
		var body struct {
			Current *float64 `json:"current"`
		}
		ok := false
		for _, t := range goalTypes {
			ok = ok || t == typ
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); !ok || err != nil ||
			body.Current == nil || *body.Current < 0 || math.IsInf(*body.Current, 0) || math.IsNaN(*body.Current) {
			http.Error(w, "bad request", 400)
			return
		}
		app.goalMu.Lock()
		if app.progress == nil {
			app.progress = map[string]float64{}
		}
		app.progress[typ] = math.Round(*body.Current*100) / 100
		app.saveGoalsLocked()
		app.goalMu.Unlock()
		app.hub.Broadcast(chat.Event{Type: "goals"})
		w.WriteHeader(204)
	})
}
