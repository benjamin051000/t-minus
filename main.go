package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// --- Configuration ---
const (
	walkToPlatformSeconds = 600 // 10 min direct walk to Davis platform
	walkToBusStopSeconds  = 300 // 5 min worst case to Broadway @ Holland St (Teele Sq)
	walkToTrainSeconds    = 120 // 2 min worst case from Holland @ Dover to Davis platform

	trainStopID     = "place-davis"
	busBoardStopID  = "2577" // Broadway @ Holland St - Teele Sq
	busAlightStopID = "2581" // Holland St @ Dover St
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
	Label        string    // e.g. "Walk" or "Bus 87"
	LeaveHomeBy  time.Time // when you need to leave
	OnPlatform   time.Time // when you'd arrive on the platform
	TrainAt      time.Time // the train you'd catch (for walk option)
	Description  string    // one-line summary for printing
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
			OnPlatform:  dep.Add(-10 * time.Second), // effectively at train time
			TrainAt:     dep,
			Description: fmt.Sprintf("walk to Davis, catch %s train (leave by %s)",
				dep.Format("3:04 PM"),
				leaveBy.Format("3:04 PM"),
			),
		})
	}
	return options
}

func showTrainOptions(options []Option) {
	walk := time.Duration(walkToPlatformSeconds) * time.Second
	fmt.Println("🚇 RED LINE — walking directly to Davis")
	fmt.Printf("   Walk time to platform: %s\n\n", formatDuration(walk))
	if len(options) == 0 {
		fmt.Println("   No catchable trains right now.")
		return
	}
	for _, o := range options {
		untilLeave := time.Until(o.LeaveHomeBy).Round(time.Minute)
		fmt.Printf("   → train at %s | leave home by %s (%s from now)\n",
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

func showBusOptions(options []Option) {
	walkToBus := time.Duration(walkToBusStopSeconds) * time.Second
	walkToTrain := time.Duration(walkToTrainSeconds) * time.Second
	fmt.Println("🚌 ROUTE 87 BUS → Red Line at Davis")
	fmt.Printf("   Walk to Teele Sq stop: %s | Walk from Dover St to platform: %s\n\n",
		formatDuration(walkToBus),
		formatDuration(walkToTrain),
	)
	if len(options) == 0 {
		fmt.Println("   No catchable buses right now.")
		return
	}
	for _, o := range options {
		untilLeave := time.Until(o.LeaveHomeBy).Round(time.Minute)
		fmt.Printf("   → %s\n", o.Description)
		fmt.Printf("      leave home in %s\n", formatDuration(untilLeave))
	}
}

// --- Recommendation ---

func recommend(trainOptions, busOptions []Option) {
	// Find the soonest option from each that gets you on the platform
	var best *Option

	for _, o := range trainOptions {
		o := o
		if best == nil || o.OnPlatform.Before(best.OnPlatform) {
			best = &o
		}
		break // first catchable is soonest
	}
	for _, o := range busOptions {
		o := o
		if best == nil || o.OnPlatform.Before(best.OnPlatform) {
			best = &o
		}
		break // first catchable is soonest
	}

	fmt.Println()
	fmt.Println("════════════════════════════════════════")
	if best == nil {
		fmt.Println("  ❌ No options available right now.")
		return
	}
	untilLeave := time.Until(best.LeaveHomeBy).Round(time.Minute)
	fmt.Printf("  ✅ Take the %s\n", best.Label)
	fmt.Printf("     %s\n", best.Description)
	fmt.Printf("     Leave home in %s\n", formatDuration(untilLeave))
	fmt.Println("════════════════════════════════════════")
}

// --- Main ---

func main() {
	trainOptions := getTrainOptions()
	busOptions := getBusOptions()

	showTrainOptions(trainOptions)
	fmt.Println()
	showBusOptions(busOptions)

	recommend(trainOptions, busOptions)
}
