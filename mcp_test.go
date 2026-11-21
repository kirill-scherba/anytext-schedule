// Copyright 2026 Kirill Scherba. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// recordedCall is one tools/call the fake installation received.
type recordedCall struct {
	Tool string
	Args map[string]any
}

// fakeInstall speaks the installation's schedule endpoint: POST /api/mcp/scheduler, JSON-RPC.
type fakeInstall struct {
	mu     sync.Mutex
	calls  []recordedCall
	answer func(tool string, args map[string]any) (structured any, text string, isError bool, status int)
	// noStructured makes the answer look like an older installation: the value travels as JSON in
	// the text part only.
	noStructured bool
}

func (f *fakeInstall) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/mcp/scheduler" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.calls = append(f.calls, recordedCall{Tool: req.Params.Name, Args: req.Params.Arguments})
		f.mu.Unlock()

		structured, text, isError, status := f.answer(req.Params.Name, req.Params.Arguments)
		if status != 0 && status != http.StatusOK {
			http.Error(w, "refused", status)
			return
		}
		result := map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
		if structured != nil && !f.noStructured {
			result["structuredContent"] = structured
		}
		if isError {
			result["isError"] = true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}
}

func (f *fakeInstall) lastCall(t *testing.T) recordedCall {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		t.Fatal("the installation received no call")
	}
	return f.calls[len(f.calls)-1]
}

func newFakeClient(t *testing.T, f *fakeInstall) *schedulerClient {
	t.Helper()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	return newSchedulerClient(srv.URL)
}

// sampleList is the answer of scheduler_list: one live task and one paused.
func sampleList() map[string]any {
	return map[string]any{
		"owner": "8578619d286ea7ab",
		"tasks": []map[string]any{
			{"id": "a1", "title": "Утренняя сводка", "action": "Собери новости", "when": "2026-12-01T06:00:00Z",
				"every": "24h0m0s", "enabled": true, "status": "pending", "runs": 3, "last_run": "2026-11-30T06:00:05Z",
				"result": "готово"},
			{"id": "a2", "title": "Продление домена", "action": "Напомни", "when": "2026-11-25T09:00:00Z",
				"every": "", "enabled": false, "status": "pending", "runs": 0},
		},
		"runs": []map[string]any{
			{"id": 12, "task_id": "a1", "title": "Утренняя сводка", "started": "2026-11-30T06:00:00Z",
				"finished": "2026-11-30T06:00:30Z", "status": "done", "result": "готово"},
		},
	}
}

// TestListReadsStructuredContent: the typed answer of a newer installation.
func TestListReadsStructuredContent(t *testing.T) {
	f := &fakeInstall{answer: func(tool string, args map[string]any) (any, string, bool, int) {
		if tool != "scheduler_list" {
			t.Errorf("tool = %s", tool)
		}
		return sampleList(), "текст", false, http.StatusOK
	}}
	c := newFakeClient(t, f)

	snap, err := c.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if snap.Owner != "8578619d286ea7ab" || len(snap.Tasks) != 2 || len(snap.Runs) != 1 {
		t.Fatalf("snapshot = %+v", snap)
	}
	if snap.Tasks[0].Every != "24h0m0s" || snap.Tasks[1].Enabled {
		t.Errorf("tasks = %+v", snap.Tasks)
	}
}

// TestListFallsBackToTextJSON: an older installation sends the same value as JSON inside the text
// part; the module reads it, so installing the module does not require updating the application.
func TestListFallsBackToTextJSON(t *testing.T) {
	raw, _ := json.Marshal(sampleList())
	f := &fakeInstall{noStructured: true, answer: func(tool string, args map[string]any) (any, string, bool, int) {
		return sampleList(), string(raw), false, http.StatusOK
	}}
	c := newFakeClient(t, f)

	snap, err := c.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(snap.Tasks) != 2 {
		t.Errorf("tasks = %+v", snap.Tasks)
	}
}

// TestToolErrorIsTheInstallationsSentence: a refused call comes back in its own words.
func TestToolErrorIsTheInstallationsSentence(t *testing.T) {
	f := &fakeInstall{answer: func(tool string, args map[string]any) (any, string, bool, int) {
		return nil, "Агент не входит в лицензию этой установки", true, http.StatusOK
	}}
	c := newFakeClient(t, f)
	if _, err := c.List(context.Background()); err == nil || !strings.Contains(err.Error(), "лицензию") {
		t.Fatalf("err = %v", err)
	}
}

// TestCreateSendsWhatTheEditorHas: the tool gets the person's fields, in the shape it expects.
func TestCreateSendsWhatTheEditorHas(t *testing.T) {
	var got map[string]any
	f := &fakeInstall{answer: func(tool string, args map[string]any) (any, string, bool, int) {
		got = args
		return map[string]any{"id": "new1", "title": args["title"], "action": args["action"],
			"when": args["when"], "enabled": true}, "ok", false, http.StatusOK
	}}
	c := newFakeClient(t, f)

	title := "Сводка"
	action := "Собери новости за день"
	when := "2026-12-01T09:00:00+03:00"
	every := "24h"
	agent := "baron"
	args, err := createArgs(taskInput{Title: &title, Action: &action, When: &when, Every: &every, Agent: &agent})
	if err != nil {
		t.Fatalf("createArgs: %v", err)
	}
	task, err := c.Create(context.Background(), args)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if task.ID != "new1" {
		t.Errorf("task = %+v", task)
	}
	if got["action"] != action || got["every"] != "24h" || got["agent"] != "baron" {
		t.Errorf("arguments = %v", got)
	}
	if got["enabled"] != true {
		t.Errorf("a task created from the screen must run: enabled = %v", got["enabled"])
	}
	if !strings.HasSuffix(got["when"].(string), "+03:00") {
		t.Errorf("when = %v, the offset was lost", got["when"])
	}
}

// TestCreateRefusesHalfATask: no text or no time is a sentence, not a broken task in the clock.
func TestCreateRefusesHalfATask(t *testing.T) {
	empty := "  "
	action := "Что-то"
	when := "2026-12-01T09:00:00+03:00"
	if _, err := createArgs(taskInput{Action: &empty, When: &when}); err == nil {
		t.Error("a task without an action was accepted")
	}
	if _, err := createArgs(taskInput{Action: &action}); err == nil {
		t.Error("a task without a time was accepted")
	}
	bad := "завтра"
	if _, err := createArgs(taskInput{Action: &action, When: &bad}); err == nil {
		t.Error("a time that is not RFC 3339 was accepted")
	}
	badEvery := "каждый день"
	if _, err := createArgs(taskInput{Action: &action, When: &when, Every: &badEvery}); err == nil {
		t.Error("a recurrence that is not a duration was accepted")
	}
}

// TestUpdateSendsOnlyTouchedFields: a partial update must not rewrite what a person did not open.
func TestUpdateSendsOnlyTouchedFields(t *testing.T) {
	title := "Новое имя"
	args, err := updateArgs("a1", taskInput{Title: &title})
	if err != nil {
		t.Fatalf("updateArgs: %v", err)
	}
	if len(args) != 2 || args["title"] != "Новое имя" {
		t.Errorf("args = %v", args)
	}

	// An emptied repeat means "one-off" and must reach the clock as an empty string.
	none := ""
	args, err = updateArgs("a1", taskInput{Every: &none})
	if err != nil {
		t.Fatalf("updateArgs: %v", err)
	}
	if got, ok := args["every"]; !ok || got != "" {
		t.Errorf("every = %v, want an empty value", args)
	}

	if _, err := updateArgs("a1", taskInput{}); err == nil {
		t.Error("an update with no fields was accepted")
	}
}
