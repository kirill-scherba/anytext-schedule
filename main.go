// Copyright 2026 Kirill Scherba. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command anytext-schedule is the schedule module of AnyText: a screen over the installation's own clock.
//
// The schedule lives inside AnyText (/api/mcp/scheduler, docs/MODULES.md): an agent creates tasks with
// scheduler_create, a person sees and edits them here. The module is a process with its own HTTP
// server on loopback; the installation starts it, proxies /api/module/tasks/... to it, tells it who is
// asking and where the installation answers (ANYTEXT_SELF) (21.11.2026).
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
)

// version is the module's own version.
const version = "0.1.2"

func main() {
	addr := flag.String("addr", "127.0.0.1:7850", "address to listen on (loopback only)")
	self := flag.String("install", "", "installation address (default: ANYTEXT_SELF or http://127.0.0.1:7787)")
	flag.Parse()

	base := strings.TrimRight(strings.TrimSpace(*self), "/")
	if base == "" {
		base = strings.TrimRight(os.Getenv("ANYTEXT_SELF"), "/")
	}
	if base == "" {
		base = "http://127.0.0.1:7787"
	}

	a := &app{clock: newSchedulerClient(base)}
	log.Printf("anytext-schedule %s: %s, installation %s", version, *addr, base)
	log.Fatal(http.ListenAndServe(*addr, a.routes()))
}
