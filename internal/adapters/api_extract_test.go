package adapters

import (
	"os"
	"path/filepath"
	"testing"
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

	endpoints, err := extractEndpoints(dir)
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
