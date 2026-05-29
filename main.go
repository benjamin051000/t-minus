package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// --- Configuration ---
const (
	walkToPlatformSeconds = 600
	walkToBusStopSeconds  = 300
	walkToTrainSeconds    = 120

	trainStopID     = "place-davis"
	busBoardStopID  = "2577"
	busAlightStopID = "2581"

	listenAddr = ":8080"
)

// --- Types ---

type Prediction struct {
	Attributes struct {
		DepartureTime string `json:"departure_time"`
		ArrivalTime   string `json:"arrival_time"`
	} `json:"attributes"`
	Relationships struct {
		Trip struct {
			Data struct {
				ID string `json:"id"`
			} `json:"data"`
		} `json:"trip"`
	} `json:"relationships"`
}

type Response struct {
	Data []Prediction `json:"data"`
}

type Option struct {
	Label       string
	LeaveHomeBy time.Time
	OnPlatform  time.Time
	TrainAt     time.Time
	Description string
}

// --- Helpers ---

func fetchPredictions(url string) ([]Prediction, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var result Response
	json.Unmarshal(body, &result)
	return result.Data, nil
}

func parseTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Minute)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm", h, m)
	}
	return fmt.Sprintf("%dm", m)
}

// --- Train ---

func getTrainOptions() []Option {
	walk := time.Duration(walkToPlatformSeconds) * time.Second
	url := "https://api-v3.mbta.com/predictions?filter[stop]=" + trainStopID + "&filter[route]=Red&sort=departure_time"
	preds, err := fetchPredictions(url)
	if err != nil {
		return nil
	}
	var options []Option
	for _, p := range preds {
		dep, ok := parseTime(p.Attributes.DepartureTime)
		if !ok {
			continue
		}
		leaveBy := dep.Add(-walk)
		if time.Until(leaveBy) < 0 {
			continue
		}
		options = append(options, Option{
			Label:       "Walk",
			LeaveHomeBy: leaveBy,
			OnPlatform:  dep,
			TrainAt:     dep,
			Description: fmt.Sprintf("walk to Davis, catch %s train (leave by %s)",
				dep.Format("3:04 PM"),
				leaveBy.Format("3:04 PM"),
			),
		})
	}
	return options
}

func writeTrainOptions(w *strings.Builder, options []Option) {
	walk := time.Duration(walkToPlatformSeconds) * time.Second
	fmt.Fprintln(w, "🚇 RED LINE — walking directly to Davis")
	fmt.Fprintf(w, "   Walk time to platform: %s\n\n", formatDuration(walk))
	if len(options) == 0 {
		fmt.Fprintln(w, "   No catchable trains right now.")
		return
	}
	for _, o := range options {
		untilLeave := time.Until(o.LeaveHomeBy).Round(time.Minute)
		fmt.Fprintf(w, "   → train at %s | leave home by %s (%s from now)\n",
			o.TrainAt.Format("3:04 PM"),
			o.LeaveHomeBy.Format("3:04 PM"),
			formatDuration(untilLeave),
		)
	}
}

// --- Bus ---

func getBusOptions() []Option {
	walkToBus := time.Duration(walkToBusStopSeconds) * time.Second
	walkToTrain := time.Duration(walkToTrainSeconds) * time.Second

	boardPreds, err := fetchPredictions("https://api-v3.mbta.com/predictions?filter[stop]=" + busBoardStopID + "&filter[route]=87&sort=departure_time")
	if err != nil {
		return nil
	}
	alightPreds, err := fetchPredictions("https://api-v3.mbta.com/predictions?filter[stop]=" + busAlightStopID + "&filter[route]=87&sort=departure_time")
	if err != nil {
		return nil
	}

	doverArrival := map[string]time.Time{}
	for _, p := range alightPreds {
		tripID := p.Relationships.Trip.Data.ID
		if tripID == "" {
			continue
		}
		arr, ok := parseTime(p.Attributes.ArrivalTime)
		if !ok {
			arr, ok = parseTime(p.Attributes.DepartureTime)
		}
		if !ok {
			continue
		}
		doverArrival[tripID] = arr
	}

	var options []Option
	for _, p := range boardPreds {
		tripID := p.Relationships.Trip.Data.ID
		dep, ok := parseTime(p.Attributes.DepartureTime)
		if !ok || tripID == "" {
			continue
		}
		arrAtDover, ok := doverArrival[tripID]
		if !ok {
			continue
		}
		leaveHome := dep.Add(-walkToBus)
		if time.Until(leaveHome) < 0 {
			continue
		}
		onPlatform := arrAtDover.Add(walkToTrain)
		options = append(options, Option{
			Label:       "Bus 87",
			LeaveHomeBy: leaveHome,
			OnPlatform:  onPlatform,
			Description: fmt.Sprintf("bus at %s → Dover St %s → platform ~%s (leave by %s)",
				dep.Format("3:04 PM"),
				arrAtDover.Format("3:04 PM"),
				onPlatform.Format("3:04 PM"),
				leaveHome.Format("3:04 PM"),
			),
		})
	}
	return options
}

func writeBusOptions(w *strings.Builder, options []Option) {
	walkToBus := time.Duration(walkToBusStopSeconds) * time.Second
	walkToTrain := time.Duration(walkToTrainSeconds) * time.Second
	fmt.Fprintln(w, "🚌 ROUTE 87 BUS → Red Line at Davis")
	fmt.Fprintf(w, "   Walk to Teele Sq stop: %s | Walk from Dover St to platform: %s\n\n",
		formatDuration(walkToBus),
		formatDuration(walkToTrain),
	)
	if len(options) == 0 {
		fmt.Fprintln(w, "   No catchable buses right now.")
		return
	}
	for _, o := range options {
		untilLeave := time.Until(o.LeaveHomeBy).Round(time.Minute)
		fmt.Fprintf(w, "   → %s\n", o.Description)
		fmt.Fprintf(w, "      leave home in %s\n", untilLeave)
	}
}

// --- Recommendation ---

func writeRecommendation(w *strings.Builder, trainOptions, busOptions []Option) {
	var best *Option
	for _, o := range trainOptions {
		o := o
		if best == nil || o.OnPlatform.Before(best.OnPlatform) {
			best = &o
		}
		break
	}
	for _, o := range busOptions {
		o := o
		if best == nil || o.OnPlatform.Before(best.OnPlatform) {
			best = &o
		}
		break
	}

	fmt.Fprintln(w, "\n════════════════════════════════════════")
	if best == nil {
		fmt.Fprintln(w, "  ❌ No options available right now.")
	} else {
		untilLeave := time.Until(best.LeaveHomeBy).Round(time.Minute)
		fmt.Fprintf(w, "  ✅ Take the %s\n", best.Label)
		fmt.Fprintf(w, "     %s\n", best.Description)
		fmt.Fprintf(w, "     Leave home in %s\n", formatDuration(untilLeave))
	}
	fmt.Fprintln(w, "════════════════════════════════════════")
}

// --- HTTP handler ---

func handler(w http.ResponseWriter, r *http.Request) {
	trainOptions := getTrainOptions()
	busOptions := getBusOptions()

	var sb strings.Builder
	loc, _ := time.LoadLocation("America/New_York")
	fmt.Fprintf(&sb, "T-Minus — updated %s\n\n", time.Now().In(loc).Format("3:04:05 PM"))
	writeTrainOptions(&sb, trainOptions)
	fmt.Fprintln(&sb)
	writeBusOptions(&sb, busOptions)
	writeRecommendation(&sb, trainOptions, busOptions)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, "<pre>%s</pre>", sb.String())
}

// --- Main ---

func main() {
	http.HandleFunc("/", handler)
	fmt.Printf("T-Minus running on %s\n", listenAddr)
	http.ListenAndServe(listenAddr, nil)
}
