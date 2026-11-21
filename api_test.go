// Copyright 2026 Kirill Scherba. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// testApp is the module's HTTP surface over a fake installation.
func testApp(t *testing.T, f *fakeInstall) *httptest.Server {
	t.Helper()
	install := httptest.NewServer(f.handler())
	t.Cleanup(install.Close)
	a := &app{clock: newSchedulerClient(install.URL)}
	srv := httptest.NewServer(a.routes())
	t.Cleanup(srv.Close)
	return srv
}

// schedulerGateway answers the tools: two tasks, one run, and the write calls echoing their input.
func schedulerGateway() *fakeInstall {
	return &fakeInstall{answer: func(tool string, args map[string]any) (any, string, bool, int) {
		switch tool {
		case "scheduler_list":
			return sampleList(), "ok", false, http.StatusOK
		case "scheduler_runs":
			return map[string]any{"runs": []map[string]any{
				{"id": 12, "task_id": "a1", "title": "Утренняя сводка", "started": "2026-11-30T06:00:00Z",
					"finished": "2026-11-30T06:00:30Z", "status": "done", "result": "готово"},
			}}, "ok", false, http.StatusOK
		case "scheduler_create", "scheduler_update":
			return map[string]any{"id": "x", "title": args["title"], "action": args["action"],
				"when": args["when"], "enabled": true}, "ok", false, http.StatusOK
		case "scheduler_toggle", "scheduler_run", "scheduler_delete":
			return map[string]any{"ok": true}, "ok", false, http.StatusOK
		}
		return nil, "unknown tool", true, http.StatusOK
	}}
}

// TestTasksAreServed: the screen asks once and gets both lists.
func TestTasksAreServed(t *testing.T) {
	srv := testApp(t, schedulerGateway())
	res, err := http.Get(srv.URL + "/api/tasks")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}
	var snap snapshot
	if err := json.NewDecoder(res.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Tasks) != 2 || len(snap.Runs) != 1 || snap.Owner == "" {
		t.Errorf("snapshot = %+v", snap)
	}
}

// TestStatusTellsReachability: "no tasks" and "the installation is off" must look different.
func TestStatusTellsReachability(t *testing.T) {
	f := &fakeInstall{answer: func(tool string, args map[string]any) (any, string, bool, int) {
		return nil, "", false, http.StatusBadGateway
	}}
	srv := testApp(t, f)
	res, err := http.Get(srv.URL + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var answer struct {
		Ready bool   `json:"ready"`
		Error string `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	if answer.Ready || answer.Error == "" {
		t.Errorf("status = %+v", answer)
	}
}

// TestCreateAndEditFromTheScreen: the three write paths reach the tools with the right arguments.
func TestCreateAndEditFromTheScreen(t *testing.T) {
	f := schedulerGateway()
	srv := testApp(t, f)

	body := `{"title":"Сводка","action":"Собери новости","when":"2026-12-01T09:00:00+03:00","every":"24h","enabled":true}`
	res, err := http.Post(srv.URL+"/api/tasks", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", res.StatusCode)
	}
	call := f.lastCall(t)
	if call.Tool != "scheduler_create" || call.Args["every"] != "24h" || call.Args["enabled"] != true {
		t.Errorf("create call = %+v", call)
	}

	req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api/tasks?id=a1",
		strings.NewReader(`{"title":"Новое имя","every":""}`))
	req.Header.Set("Content-Type", "application/json")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", res.StatusCode)
	}
	call = f.lastCall(t)
	if call.Tool != "scheduler_update" || call.Args["id"] != "a1" || call.Args["every"] != "" {
		t.Errorf("update call = %+v", call)
	}
}

// TestToggleRunDelete: each button reaches its tool.
func TestToggleRunDelete(t *testing.T) {
	f := schedulerGateway()
	srv := testApp(t, f)

	for _, path := range []string{
		"/api/tasks/toggle?id=a1&enabled=false",
		"/api/tasks/run?id=a1",
	} {
		res, err := http.Post(srv.URL+path, "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: status = %d", path, res.StatusCode)
		}
	}
	call := f.lastCall(t)
	if call.Tool != "scheduler_run" || call.Args["id"] != "a1" {
		t.Errorf("run call = %+v", call)
	}

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/tasks?id=a1", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d", res.StatusCode)
	}
	if call := f.lastCall(t); call.Tool != "scheduler_delete" || call.Args["id"] != "a1" {
		t.Errorf("delete call = %+v", call)
	}
}

// TestToggleNeedsTheSwitch: a toggle without enabled is a mistake, not a pause.
func TestToggleNeedsTheSwitch(t *testing.T) {
	srv := testApp(t, schedulerGateway())
	res, err := http.Post(srv.URL+"/api/tasks/toggle?id=a1", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", res.StatusCode)
	}
}

// TestCreateRefusesWithoutAction: the screen gets a sentence, the clock gets nothing.
func TestCreateRefusesWithoutAction(t *testing.T) {
	srv := testApp(t, schedulerGateway())
	res, err := http.Post(srv.URL+"/api/tasks", "application/json",
		strings.NewReader(`{"action":"  ","when":"2026-12-01T09:00:00+03:00"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", res.StatusCode)
	}
}

// TestRunsAskTheJournal: ?id= narrows the journal to one task.
func TestRunsAskTheJournal(t *testing.T) {
	f := schedulerGateway()
	srv := testApp(t, f)
	res, err := http.Get(srv.URL + "/api/runs?id=a1&limit=5")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var answer struct {
		Runs []Run `json:"runs"`
	}
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	if len(answer.Runs) != 1 {
		t.Errorf("runs = %+v", answer.Runs)
	}
	call := f.lastCall(t)
	if call.Tool != "scheduler_runs" || call.Args["id"] != "a1" || call.Args["limit"] != float64(5) {
		t.Errorf("call = %+v", call)
	}
}

// TestPageIsSelfContained: the styles and the script travel inside the page. A <link> or a
// <script src> cannot carry the account token through the relay (21.11.2026, the calendar module).
func TestPageIsSelfContained(t *testing.T) {
	srv := testApp(t, schedulerGateway())
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/ui/", nil)
	req.Header.Set("X-AnyText-Prefix", "/api/module/tasks")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)

	for _, forbidden := range []string{`<script src=`, `<link rel="stylesheet"`} {
		if strings.Contains(html, forbidden) {
			t.Errorf("page asks the browser for a separate file (%s): it will not load through the relay", forbidden)
		}
	}
	for _, needle := range []string{`.topbar`, `function render()`, `href="/api/module/tasks/"`} {
		if !strings.Contains(html, needle) {
			t.Errorf("page does not contain %q", needle)
		}
	}
	if strings.Contains(html, "{{") {
		t.Error("template markers left in the page")
	}
}
