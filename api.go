// Copyright 2026 Kirill Scherba. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// api.go — the module's own HTTP API: what its screen asks and what it changes.
//
// Every call here is made by the screen through the installation's proxy, which has already checked
// who is asking (docs/MODULES.md in anytext-gui). The tasks themselves live in the installation: this
// module is a window, not a second clock.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// app is the module with its single dependency: the schedule of one installation.
type app struct {
	clock *schedulerClient
}

// routes is the whole surface of the module.
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	mux.HandleFunc("GET /api/status", a.status)
	mux.HandleFunc("GET /api/tasks", a.tasks)
	mux.HandleFunc("POST /api/tasks", a.create)
	mux.HandleFunc("PATCH /api/tasks", a.update)
	mux.HandleFunc("DELETE /api/tasks", a.delete)
	mux.HandleFunc("POST /api/tasks/toggle", a.toggle)
	mux.HandleFunc("POST /api/tasks/run", a.runNow)
	mux.HandleFunc("GET /api/runs", a.runs)
	// The screen is one document: its styles and its script come inside it (ui.go explains why).
	mux.HandleFunc("GET /ui/", a.page)
	return mux
}

// status says whether the schedule answers at all: the screen must be able to tell "no tasks" from
// "the installation is not reachable".
func (a *app) status(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	snap, err := a.clock.List(ctx)
	answer := map[string]any{
		"version": version,
		"install": a.clock.base,
		"ready":   err == nil,
	}
	if err == nil {
		answer["tasks"] = len(snap.Tasks)
	} else {
		answer["error"] = err.Error()
	}
	writeJSON(w, http.StatusOK, answer)
}

// tasks answers with the tasks and the tail of the journal in one call: the screen draws both.
func (a *app) tasks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	snap, err := a.clock.List(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

// runs answers with the journal of one task (?id=) or of all of them (?limit=, default 20).
func (a *app) runs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	runs, err := a.clock.Runs(ctx, q.Get("id"), limit)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

// taskInput is what the editor sends. Pointers tell "not sent" from "sent empty": an erased agent is
// erased, an untouched field is left alone.
type taskInput struct {
	Title   *string `json:"title"`
	Action  *string `json:"action"`
	When    *string `json:"when"`
	Every   *string `json:"every"`
	Agent   *string `json:"agent"`
	Model   *string `json:"model"`
	Enabled *bool   `json:"enabled"`
}

// create writes a task.
func (a *app) create(w http.ResponseWriter, r *http.Request) {
	var in taskInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("тело запроса не разобрано: %w", err))
		return
	}
	args, err := createArgs(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	task, err := a.clock.Create(ctx, args)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

// update changes the fields a person edited.
func (a *app) update(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, errors.New("нужен id задачи"))
		return
	}
	var in taskInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("тело запроса не разобрано: %w", err))
		return
	}
	args, err := updateArgs(id, in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	task, err := a.clock.Update(ctx, args)
	if err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task": task})
}

// toggle pauses or resumes a task.
func (a *app) toggle(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := q.Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, errors.New("нужен id задачи"))
		return
	}
	enabled, err := strconv.ParseBool(q.Get("enabled"))
	if err != nil {
		writeError(w, http.StatusBadRequest, errors.New("нужен параметр enabled=true|false"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := a.clock.Toggle(ctx, id, enabled); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "enabled": enabled})
}

// runNow runs a task without waiting for its time.
func (a *app) runNow(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, errors.New("нужен id задачи"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := a.clock.RunNow(ctx, id); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"started": true, "id": id})
}

// delete removes a task; the journal stays.
func (a *app) delete(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, errors.New("нужен id задачи"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := a.clock.Delete(ctx, id); err != nil {
		writeError(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

// createArgs turns the editor into the arguments of scheduler_create.
func createArgs(in taskInput) (map[string]any, error) {
	if in.Action == nil || strings.TrimSpace(*in.Action) == "" {
		return nil, errors.New("нужно, что именно делать")
	}
	if in.When == nil || strings.TrimSpace(*in.When) == "" {
		return nil, errors.New("нужно время первого запуска")
	}
	when, err := parseWhen(*in.When)
	if err != nil {
		return nil, err
	}
	every, err := parseEvery(in.Every)
	if err != nil {
		return nil, err
	}
	args := map[string]any{
		"action":  *in.Action,
		"when":    when.Format(time.RFC3339),
		"enabled": in.Enabled == nil || *in.Enabled,
	}
	if in.Title != nil {
		args["title"] = strings.TrimSpace(*in.Title)
	}
	if every != "" {
		args["every"] = every
	}
	if in.Agent != nil {
		args["agent"] = strings.TrimSpace(*in.Agent)
	}
	if in.Model != nil {
		args["model"] = strings.TrimSpace(*in.Model)
	}
	return args, nil
}

// updateArgs turns the editor into the fields a person touched.
func updateArgs(id string, in taskInput) (map[string]any, error) {
	args := map[string]any{"id": id}
	if in.Title != nil {
		args["title"] = strings.TrimSpace(*in.Title)
	}
	if in.Action != nil {
		if strings.TrimSpace(*in.Action) == "" {
			return nil, errors.New("задача без текста не бывает")
		}
		args["action"] = *in.Action
	}
	if in.When != nil && strings.TrimSpace(*in.When) != "" {
		when, err := parseWhen(*in.When)
		if err != nil {
			return nil, err
		}
		args["when"] = when.Format(time.RFC3339)
	}
	if in.Every != nil {
		every, err := parseEvery(in.Every)
		if err != nil {
			return nil, err
		}
		args["every"] = every // an empty value means "one-off" and is sent as it is
	}
	if in.Agent != nil {
		args["agent"] = strings.TrimSpace(*in.Agent)
	}
	if in.Model != nil {
		args["model"] = strings.TrimSpace(*in.Model)
	}
	if len(args) == 1 {
		return nil, errors.New("нечего менять")
	}
	return args, nil
}

// parseWhen reads a moment: RFC 3339 with an offset, which is what a browser writes from a
// datetime-local field.
func parseWhen(raw string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, errors.New("время: нужен RFC 3339 со смещением")
	}
	return t, nil
}

// parseEvery checks a recurrence: a Go duration ("24h", "30m") or empty for a one-off.
func parseEvery(raw *string) (string, error) {
	if raw == nil {
		return "", nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return "", nil
	}
	if d, err := time.ParseDuration(value); err != nil || d <= 0 {
		return "", errors.New("повтор: длительность вида 30m, 6h, 24h или пусто")
	}
	return value, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]any{"error": err.Error()})
}
