package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/mudler/localrecall/rag"
)

// Creating a collection that is already loaded must not build a new engine:
// the new one would replace the live one in the map, and the live one would
// never be closed.
func TestCreateCollectionReusesLoadedCollection(t *testing.T) {
	origEngine := vectorEngine
	// An unknown engine makes newVectorEngine fail, so the test detects any
	// attempt to build a new engine.
	vectorEngine = "unknown-engine-for-test"
	defer func() { vectorEngine = origEngine }()

	loaded := &rag.PersistentKB{}
	colls := collectionList{"docs": loaded}

	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/api/collections", strings.NewReader(`{"name":"docs"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()

	if err := createCollection(colls, nil, "", 0, 0)(e.NewContext(req, rec)); err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	if colls["docs"] != loaded {
		t.Fatal("the loaded collection was replaced")
	}
}

func TestResetKeepsChromemCollectionAvailable(t *testing.T) {
	origEngine, origLookup := vectorEngine, lookupCollection
	t.Cleanup(func() {
		vectorEngine, lookupCollection = origEngine, origLookup
	})
	vectorEngine = "chromem"

	kb, err := rag.NewPersistentChromeCollection(nil, "docs", t.TempDir(), t.TempDir(), "", 400, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(kb.Close)
	colls := collectionList{"docs": kb}
	lookupCollection = func(name string) (*rag.PersistentKB, bool) {
		return resolveCollection(colls, nil, name, 400, 0)
	}

	e := echo.New()
	e.POST("/api/collections/:name/reset", reset)
	e.GET("/api/collections/:name/entries", listFiles(colls))
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodPost, "/api/collections/docs/reset", nil),
		httptest.NewRequest(http.MethodGet, "/api/collections/docs/entries", nil),
	} {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: status = %d, want %d; body: %s", req.Method, req.URL.Path, rec.Code, http.StatusOK, rec.Body)
		}
	}
}
