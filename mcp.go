// Copyright 2026 Kirill Scherba. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// mcp.go — the module's hand into the task clock of the installation.
//
// The schedule lives inside AnyText (`/api/mcp/scheduler`, docs/MODULES.md): the same tasks an agent
// creates with scheduler_create, a person sees and edits here. The module holds no tasks of its own
// and no database: one source of truth, two doors (21.11.2026).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"
)

// schedulerClient calls the tools of one installation's schedule.
type schedulerClient struct {
	base string // the installation, e.g. http://127.0.0.1:7787
	http *http.Client
	id   atomic.Int64
}

func newSchedulerClient(base string) *schedulerClient {
	return &schedulerClient{base: base, http: &http.Client{Timeout: 60 * time.Second}}
}

// Task is one scheduled task, as the installation describes it. When is the next moment it must run
// (RFC 3339, UTC), Every is a Go duration ("24h") or empty for a one-off.
type Task struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Action  string `json:"action"`
	Agent   string `json:"agent,omitempty"`
	Model   string `json:"model,omitempty"`
	When    string `json:"when"`
	Every   string `json:"every"`
	Enabled bool   `json:"enabled"`
	Status  string `json:"status"`
	Owner   string `json:"owner,omitempty"`
	Runs    int    `json:"runs"`
	LastRun string `json:"last_run,omitempty"`
	Result  string `json:"result,omitempty"`
	Created string `json:"created,omitempty"`
	Updated string `json:"updated,omitempty"`
}

// Run is one execution from the journal.
type Run struct {
	ID        int64  `json:"id"`
	TaskID    string `json:"task_id"`
	Title     string `json:"title"`
	Started   string `json:"started"`
	Finished  string `json:"finished,omitempty"`
	Status    string `json:"status"`
	Result    string `json:"result,omitempty"`
	SessionID string `json:"session_id,omitempty"`
}

// snapshot is what the screen draws: the tasks, the journal and the installation that owns them.
type snapshot struct {
	Owner string `json:"owner,omitempty"`
	Tasks []Task `json:"tasks"`
	Runs  []Run  `json:"runs"`
}

// rpcResponse is the part of a JSON-RPC answer this module reads.
type rpcResponse struct {
	Result *struct {
		Content           []struct{ Type, Text string } `json:"content"`
		StructuredContent json.RawMessage               `json:"structuredContent"`
		IsError           bool                          `json:"isError"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// call runs one tool and answers with its typed value.
//
// A newer installation sends structuredContent; an older one sends the same value as pretty-printed
// JSON in the text part (the schedule endpoint has always marshalled its answer), so both are read
// and an installation older than the module still works.
func (c *schedulerClient) call(ctx context.Context, tool string, args map[string]any) (json.RawMessage, error) {
	if args == nil {
		args = map[string]any{}
	}
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      c.id.Add(1),
		"method":  "tools/call",
		"params":  map[string]any{"name": tool, "arguments": args},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/mcp/scheduler", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("установка %s не ответила: %w", c.base, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("установка ответила %s: %s", resp.Status, trim(data))
	}

	var out rpcResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("ответ установки не разобран: %w", err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("%s", out.Error.Message)
	}
	if out.Result == nil {
		return nil, fmt.Errorf("установка ответила без результата")
	}
	if out.Result.IsError {
		return nil, fmt.Errorf("%s", firstText(out.Result.Content))
	}
	if len(out.Result.StructuredContent) > 0 && string(out.Result.StructuredContent) != "null" {
		return out.Result.StructuredContent, nil
	}
	text := firstText(out.Result.Content)
	if text == "" {
		return nil, fmt.Errorf("пустой ответ инструмента %s", tool)
	}
	// An older installation: the answer is JSON in the text part.
	var raw json.RawMessage
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, fmt.Errorf("ответ инструмента %s не JSON: %w", tool, err)
	}
	return raw, nil
}

// List answers with the tasks and the tail of the journal.
func (c *schedulerClient) List(ctx context.Context) (snapshot, error) {
	raw, err := c.call(ctx, "scheduler_list", nil)
	if err != nil {
		return snapshot{}, err
	}
	var snap snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return snapshot{}, fmt.Errorf("список задач не разобран: %w", err)
	}
	if snap.Tasks == nil {
		snap.Tasks = []Task{}
	}
	if snap.Runs == nil {
		snap.Runs = []Run{}
	}
	return snap, nil
}

// Runs answers with the journal of one task, or of all of them when id is empty.
func (c *schedulerClient) Runs(ctx context.Context, id string, limit int) ([]Run, error) {
	args := map[string]any{"limit": limit}
	if id != "" {
		args["id"] = id
	}
	raw, err := c.call(ctx, "scheduler_runs", args)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Runs []Run `json:"runs"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return nil, fmt.Errorf("журнал не разобран: %w", err)
	}
	if answer.Runs == nil {
		answer.Runs = []Run{}
	}
	return answer.Runs, nil
}

// Create writes a task and answers with it as the installation stored it.
func (c *schedulerClient) Create(ctx context.Context, args map[string]any) (Task, error) {
	raw, err := c.call(ctx, "scheduler_create", args)
	if err != nil {
		return Task{}, err
	}
	return taskFrom(raw)
}

// Update changes a task and answers with the result.
func (c *schedulerClient) Update(ctx context.Context, args map[string]any) (Task, error) {
	raw, err := c.call(ctx, "scheduler_update", args)
	if err != nil {
		return Task{}, err
	}
	return taskFrom(raw)
}

// Toggle pauses or resumes a task.
func (c *schedulerClient) Toggle(ctx context.Context, id string, enabled bool) error {
	_, err := c.call(ctx, "scheduler_toggle", map[string]any{"id": id, "enabled": enabled})
	return err
}

// RunNow runs a task without waiting for its time.
func (c *schedulerClient) RunNow(ctx context.Context, id string) error {
	_, err := c.call(ctx, "scheduler_run", map[string]any{"id": id})
	return err
}

// Delete removes a task; its runs stay in the journal.
func (c *schedulerClient) Delete(ctx context.Context, id string) error {
	_, err := c.call(ctx, "scheduler_delete", map[string]any{"id": id})
	return err
}

// taskFrom reads a task out of an answer of create and update.
func taskFrom(raw json.RawMessage) (Task, error) {
	var task Task
	if err := json.Unmarshal(raw, &task); err != nil {
		return Task{}, fmt.Errorf("задача не разобрана: %w", err)
	}
	if task.ID == "" {
		return Task{}, fmt.Errorf("установка не вернула задачу")
	}
	return task, nil
}

func firstText(items []struct{ Type, Text string }) string {
	if len(items) == 0 {
		return ""
	}
	return items[0].Text
}

func trim(data []byte) string {
	const max = 300
	if len(data) > max {
		return string(data[:max]) + "…"
	}
	return string(data)
}
