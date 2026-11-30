package main

import (
	"fmt"
	"sort"
	"strings"
)

// StageSummary is the mock-model digest for one lifecycle stage.
// Only confirmed events are eligible as sources.
type StageSummary struct {
	Stage    string   `json:"stage"`
	Count    int      `json:"count"`
	Channels []string `json:"channels"` // present channels; missing ones render empty in UI
	Text     string   `json:"text"`
	Sources  []string `json:"sources"` // IDs of confirmed events cited
}

// Summarizer is the local mock model interface.
type Summarizer interface {
	Summarize(customerID string, events []Event) []StageSummary
}

// MockSummarizer is a deterministic, dependency-free stand-in for an
// LLM. It only ever reads confirmed events.
type MockSummarizer struct{}

func (MockSummarizer) Summarize(customerID string, events []Event) []StageSummary {
	byStage := map[string][]Event{}
	for _, ev := range events {
		if ev.CustomerID != customerID || ev.Status != "confirmed" {
			continue
		}
		byStage[ev.Stage] = append(byStage[ev.Stage], ev)
	}

	out := make([]StageSummary, 0, len(byStage))
	for stage, evs := range byStage {
		sort.SliceStable(evs, func(i, j int) bool {
			return evs[i].EventTime.Before(evs[j].EventTime)
		})
		channelSet := map[string]bool{}
		sources := make([]string, 0, len(evs))
		titles := make([]string, 0, len(evs))
		for _, ev := range evs {
			sources = append(sources, ev.ID)
			titles = append(titles, fmt.Sprintf("%s(%s)", ev.Title, ev.Type))
			for _, ch := range ev.Channels {
				channelSet[ch] = true
			}
		}
		channels := []string{}
		for _, ch := range KnownChannels {
			if channelSet[ch] {
				channels = append(channels, ch)
			}
		}
		text := fmt.Sprintf("阶段 %s 共 %d 条已确认事件：%s。",
			stage, len(evs), strings.Join(titles, "；"))
		out = append(out, StageSummary{
			Stage:    stage,
			Count:    len(evs),
			Channels: channels,
			Text:     text,
			Sources:  sources,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Stage < out[j].Stage })
	return out
}
