package ofs

import (
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/swnger/gh-factory/internal/githubapi"
)

type trigger struct {
	Provider string            `json:"provider" yaml:"provider"`
	Event    string            `json:"event" yaml:"event"`
	Filter   githubapi.Options `json:"filter" yaml:"filter,omitempty"`
	Copilot  githubapi.Options `json:"x-copilot" yaml:"x-copilot,omitempty"`
	Schedule *struct {
		Cron string `json:"cron" yaml:"cron"`
	} `json:"schedule" yaml:"schedule,omitempty"`
}

func interval(cron string) (githubapi.Options, error) {
	switch strings.TrimSpace(cron) {
	case "@hourly":
		cron = "0 * * * *"
	case "@daily", "@midnight":
		cron = "0 0 * * *"
	case "@weekly":
		cron = "0 0 * * 0"
	}
	p := strings.Fields(cron)
	invalid := fmt.Errorf("unsupported UTC cron %q: expected an hourly, daily or weekly quarter-hour schedule", cron)
	if len(p) != 5 || p[2] != "*" || p[3] != "*" {
		return nil, invalid
	}
	minute, err := strconv.Atoi(p[0])
	if err != nil || minute < 0 || minute > 45 || minute%15 != 0 {
		return nil, invalid
	}
	o := githubapi.Options{}
	cadence := "hourly"
	if p[1] == "*" {
		if minute != 0 || p[4] != "*" {
			return nil, invalid
		}
	} else {
		hour, err := strconv.Atoi(p[1])
		if err != nil || hour < 0 || hour > 23 {
			return nil, invalid
		}
		o["hour_utc"], o["minute_utc"], cadence = hour, minute, "daily"
		if p[4] != "*" {
			day, err := strconv.Atoi(p[4])
			if err != nil || day < 0 || day > 6 {
				return nil, invalid
			}
			o["day_of_week"], cadence = day, "weekly"
		}
	}
	o["cadence"] = []any{cadence}
	return o, nil
}

func buildTriggers(ts []trigger, scope string) (githubapi.Triggers, error) {
	out := map[string]any{}
	result := githubapi.Triggers{}
	for _, t := range ts {
		event := t.Event
		opts := githubapi.Options{}
		if t.Provider == "github" && event == "manual" {
			if len(ts) != 1 || len(t.Filter)+len(t.Copilot) != 0 || t.Schedule != nil {
				return nil, fmt.Errorf("manual must stand alone without options")
			}
			continue // Manual-only automations have an empty REST trigger map.
		}
		if t.Provider == "schedule" {
			if event != "cron_fired" || t.Schedule == nil || len(t.Filter) > 0 {
				return nil, fmt.Errorf("expected schedule/cron_fired with schedule.cron and no filter")
			}
			var err error
			opts, err = interval(t.Schedule.Cron)
			if err != nil {
				return nil, err
			}
			event = "interval"
		} else {
			if t.Schedule != nil {
				return nil, fmt.Errorf("schedule is only valid on schedule/cron_fired")
			}
			maps.Copy(opts, t.Filter)
		}
		if _, ok := result[event]; ok {
			return nil, fmt.Errorf("duplicate trigger %q", event)
		}
		if _, explicit := opts["write_scope"]; !explicit && scope != "" {
			opts["write_scope"] = scope
		}
		maps.Copy(opts, t.Copilot)
		result[event], out[event] = opts, opts
	}
	if err := validate("triggers", out); err != nil {
		return nil, err
	}
	if o := result["interval"]; o != nil {
		for _, cadence := range o["cadence"].([]any) {
			if cadence == "hourly" && o["minute_utc"] != nil {
				return nil, fmt.Errorf("hourly cadence cannot specify minute_utc")
			}
		}
	}
	return result, nil
}

func checkReferences(f *Factory) error {
	done, visiting := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(slug string) error {
		if visiting[slug] {
			return fmt.Errorf("cyclic automation reference at %s", slug)
		}
		if done[slug] {
			return nil
		}
		visiting[slug] = true
		for _, o := range f.Automations[slug].Triggers {
			ids, _ := o["automation_ids"].([]any)
			for _, v := range ids {
				ref := v.(string)
				if _, ok := f.Automations[ref]; !ok {
					return fmt.Errorf("%s: unknown upstream automation %q (use a directory slug)", slug, ref)
				}
				if err := visit(ref); err != nil {
					return err
				}
			}
		}
		done[slug], visiting[slug] = true, false
		return nil
	}
	for _, slug := range f.Slugs() {
		if err := visit(slug); err != nil {
			return err
		}
	}
	return nil
}
