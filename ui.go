// Copyright 2026 Kirill Scherba. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// ui.go — the module's screen. It is one self-contained document: the styles and the script travel
// inside the HTML.
//
// A module's frame is filled through the relay, and a <link> or a <script src> from that frame carries
// no account token: the relay refuses it, and a module split into files shows bare HTML on a white
// background (docs/MODULES.md in anytext-gui, 21.11.2026).
package main

import (
	"embed"
	"html/template"
	"net/http"
	"strings"
)

//go:embed ui/index.html ui/app.js ui/style.css
var uiFS embed.FS

// pageTemplate is index.html with the one thing the server knows: where the module is mounted.
var pageTemplate = template.Must(template.ParseFS(uiFS, "ui/index.html"))

var (
	pageStyle  = template.CSS(mustAsset("style.css"))
	pageScript = template.JS(mustAsset("app.js"))
)

// page serves the screen. The prefix comes from the installation ("/api/module/tasks"); a <base href>
// built from it makes the page's own requests land on the module's root.
func (a *app) page(w http.ResponseWriter, r *http.Request) {
	prefix := r.Header.Get("X-AnyText-Prefix")
	if prefix == "" {
		prefix = "/api/module/tasks"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = pageTemplate.Execute(w, map[string]any{
		"Prefix":  strings.TrimRight(prefix, "/"),
		"Person":  r.Header.Get("X-AnyText-Person"),
		"Version": version,
		"Style":   pageStyle,
		"Script":  pageScript,
	})
}

// mustAsset reads one file of the screen at start: a missing file is a broken build, not a screen
// that half works.
func mustAsset(name string) string {
	data, err := uiFS.ReadFile("ui/" + name)
	if err != nil {
		panic("anytext-tasks: " + err.Error())
	}
	return string(data)
}
