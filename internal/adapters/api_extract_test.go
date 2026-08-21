package adapters

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rayyan-41/Tinkit/internal/pathfilter"
)

func TestAPIExtractAdapter_Properties(t *testing.T) {
	a := NewAPIExtractAdapter()
	if a.Name() != "api-extract" {
		t.Errorf("expected api-extract, got %q", a.Name())
	}
	if a.Category() != "api" {
		t.Errorf("expected api, got %q", a.Category())
	}
}

func TestExtractEndpointsFromFile_FastAPI(t *testing.T) {
	dir := t.TempDir()
	appFile := filepath.Join(dir, "main.py")
	os.WriteFile(appFile, []byte(`from fastapi import FastAPI
app = FastAPI()

@app.get("/users")
async def get_users():
    return []

@app.post("/users")
async def create_user():
    return {}
`), 0644)

	endpoints, err := extractEndpointsFromFile(dir, appFile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(endpoints) < 2 {
		t.Fatalf("expected at least 2 endpoints, got %d", len(endpoints))
	}
	if endpoints[0].Method != "GET" {
		t.Errorf("expected GET, got %q", endpoints[0].Method)
	}
	if endpoints[0].Path != "/users" {
		t.Errorf("expected /users, got %q", endpoints[0].Path)
	}
}

func TestExtractEndpointsFromFile_Express(t *testing.T) {
	dir := t.TempDir()
	appFile := filepath.Join(dir, "app.js")
	os.WriteFile(appFile, []byte(`const express = require('express');
const app = express();

app.get('/api/users', (req, res) => {
    res.json([]);
});

app.post('/api/login', (req, res) => {
    res.json({});
});
`), 0644)

	endpoints, err := extractEndpointsFromFile(dir, appFile)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(endpoints) != 2 {
		t.Fatalf("expected 2 endpoints, got %d", len(endpoints))
	}
}

func TestExtractEndpoints(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "app.py"), []byte(`from fastapi import FastAPI
app = FastAPI()

@app.get("/health")
async def health():
    return {"status": "ok"}
`), 0644)

	endpoints, err := extractEndpoints(dir, pathfilter.NewExcluder(nil))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(endpoints) < 1 {
		t.Fatalf("expected at least 1 endpoint, got %d", len(endpoints))
	}
	if endpoints[0].Path != "/health" {
		t.Errorf("expected /health, got %q", endpoints[0].Path)
	}
}

// A Python decorator like @app.post(...) matches the Express pattern too, so
// running every regex against every file counted each such route twice.
func TestExtractEndpoints_NoCrossLanguageDoubleCount(t *testing.T) {
	dir := t.TempDir()
	src := `from fastapi import FastAPI

app = FastAPI()

@app.post("/auth/login")
async def login(): return {}

@app.get("/auth/me")
async def me(): return {}
`
	if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := extractEndpoints(dir, pathfilter.NewExcluder(nil))
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 endpoints, got %d: %+v", len(got), got)
	}
}

// FastAPI's idiomatic pattern declares routes on an APIRouter, not on the app.
// fixture-python-fastapi uses it, and every one of its endpoints was missed.
func TestExtractEndpoints_RouterScopedDecorators(t *testing.T) {
	dir := t.TempDir()
	src := `from fastapi import APIRouter

router = APIRouter(prefix="/auth")

@router.post("/login")
async def login(): return {}

@router.get("/me")
async def me(): return {}
`
	if err := os.WriteFile(filepath.Join(dir, "routes.py"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := extractEndpoints(dir, pathfilter.NewExcluder(nil))
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 router-scoped endpoints, got %d: %+v", len(got), got)
	}
}

// Output paths are compared and grouped across platforms, so they must not
// carry the host separator.
func TestExtractEndpoints_PathsAreSlashNormalized(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "auth")
	if err := os.MkdirAll(sub, 0755); err != nil {
		t.Fatal(err)
	}
	src := "@router.get(\"/me\")\nasync def me(): return {}\n"
	if err := os.WriteFile(filepath.Join(sub, "routes.py"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := extractEndpoints(dir, pathfilter.NewExcluder(nil))
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 endpoint, got %d", len(got))
	}
	if got[0].File != "auth/routes.py" {
		t.Errorf("expected forward-slash path, got %q", got[0].File)
	}
}

// Spring splits one route across a class-level @RequestMapping and a
// method-level @GetMapping. Read separately, the class annotation became an
// endpoint with the invented method "REQUEST" and every method path was
// published without the prefix it actually serves under.
func TestExtractEndpoints_SpringControllerBasePath(t *testing.T) {
	src := `package com.example.demo.orders;

import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/orders")
public class OrderController {

    @GetMapping("")
    public String list() {
        return "[]";
    }

    @GetMapping("/{id}")
    public String get(@PathVariable Long id) {
        return "{}";
    }

    @PostMapping
    public String create() {
        return "{}";
    }

    @DeleteMapping("/{id}")
    public String cancel(@PathVariable Long id) {
        return "{}";
    }
}
`
	dir := t.TempDir()
	path := filepath.Join(dir, "OrderController.java")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	endpoints, err := extractEndpointsFromFile(dir, path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := map[string]string{}
	for _, e := range endpoints {
		got[e.Method+" "+e.Path] = e.Handler
	}

	want := map[string]string{
		"GET /orders":         "OrderController.java::list",
		"GET /orders/{id}":    "OrderController.java::get",
		"POST /orders":        "OrderController.java::create",
		"DELETE /orders/{id}": "OrderController.java::cancel",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d endpoints, want %d: %v", len(got), len(want), got)
	}
	for route, handler := range want {
		if got[route] != handler {
			t.Errorf("%s: handler = %q, want %q", route, got[route], handler)
		}
	}

	// The class-level @RequestMapping is a base path, not a route.
	for _, e := range endpoints {
		if e.Method == "REQUEST" {
			t.Errorf("class-level @RequestMapping emitted as an endpoint: %+v", e)
		}
	}
}

func TestSpringPath(t *testing.T) {
	cases := []struct{ base, path, want string }{
		{"/orders", "/{id}", "/orders/{id}"},
		{"/orders", "", "/orders"},
		{"/orders/", "/{id}", "/orders/{id}"},
		{"", "/login", "/login"},
		{"/auth", "login", "/auth/login"},
		{"", "", "/"},
	}
	for _, c := range cases {
		if got := springPath(c.base, c.path); got != c.want {
			t.Errorf("springPath(%q, %q) = %q, want %q", c.base, c.path, got, c.want)
		}
	}
}
