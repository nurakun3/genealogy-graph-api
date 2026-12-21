package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"genealogy/internal/graph"
)

type stubService struct {
	people []graph.Person
	edges  []graph.Relationship
}

func (s *stubService) People(context.Context) ([]graph.Person, error) { return s.people, nil }
func (s *stubService) Person(_ context.Context, id int64) (graph.Person, error) {
	for _, p := range s.people {
		if p.ID == id {
			return p, nil
		}
	}
	return graph.Person{}, graph.ErrMissing
}
func (s *stubService) Relationships(context.Context) ([]graph.Relationship, error) {
	return s.edges, nil
}
func (s *stubService) Relationship(_ context.Context, id int64) (graph.Relationship, error) {
	for _, e := range s.edges {
		if e.ID == id {
			return e, nil
		}
	}
	return graph.Relationship{}, graph.ErrMissing
}
func (s *stubService) Relatives(_ context.Context, id int64, _ graph.Kin) ([]graph.Person, error) {
	if _, err := s.Person(context.Background(), id); err != nil {
		return nil, err
	}
	return []graph.Person{}, nil
}
func (s *stubService) SavePerson(_ context.Context, id int64, name string) (graph.Person, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return graph.Person{}, graph.Invalid("пустое имя")
	}
	if id == 0 {
		p := graph.Person{ID: int64(len(s.people) + 1), Name: name}
		s.people = append(s.people, p)
		return p, nil
	}
	for i, p := range s.people {
		if p.ID == id {
			s.people[i].Name = name
			return s.people[i], nil
		}
	}
	return graph.Person{}, graph.ErrMissing
}
func (s *stubService) SaveRelationship(_ context.Context, id, parent, child int64) (graph.Relationship, error) {
	if parent == child {
		return graph.Relationship{}, graph.Invalid("самоссылка")
	}
	if id == 0 {
		e := graph.Relationship{ID: int64(len(s.edges) + 1), ParentID: parent, ChildID: child}
		s.edges = append(s.edges, e)
		return e, nil
	}
	return graph.Relationship{}, graph.ErrMissing
}
func (s *stubService) DeletePerson(_ context.Context, id int64) error {
	for i, p := range s.people {
		if p.ID == id {
			s.people = append(s.people[:i], s.people[i+1:]...)
			return nil
		}
	}
	return graph.ErrMissing
}
func (s *stubService) DeleteRelationship(context.Context, int64) error { return graph.ErrMissing }

func TestSwaggerUIAndSpec(t *testing.T) {
	h := New(&stubService{})

	for _, path := range []string{"/docs", "/swagger", "/swagger/"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code < 300 || rec.Code >= 400 || rec.Header().Get("Location") != "/docs/" {
			t.Fatalf("GET %s: status=%d location=%q", path, rec.Code, rec.Header().Get("Location"))
		}
	}

	for _, asset := range []string{
		"/docs/",
		"/docs/openapi.json",
		"/docs/assets/swagger-ui.css",
		"/docs/assets/index.css",
		"/docs/assets/swagger-ui-bundle.js",
		"/docs/assets/favicon-32x32.png",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, asset, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("GET %s: status=%d len=%d", asset, rec.Code, rec.Body.Len())
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs/openapi.json", nil))
	var spec struct {
		OpenAPI string                       `json:"openapi"`
		Paths   map[string]map[string]any    `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("invalid openapi.json: %v", err)
	}
	if spec.OpenAPI != "3.0.3" || len(spec.Paths) != 7 {
		t.Fatalf("unexpected spec header: version=%q paths=%d", spec.OpenAPI, len(spec.Paths))
	}
}

func TestRESTHandlers(t *testing.T) {
	h := New(&stubService{})

	// Create person -> 201 + Location
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/people", strings.NewReader(`{"name":"Айжан"}`)))
	if rec.Code != http.StatusCreated || rec.Header().Get("Location") != "/api/people/1" {
		t.Fatalf("POST /api/people: status=%d location=%q body=%s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}

	// Unknown field -> 400
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/people", strings.NewReader(`{"name":"Айжан","extra":1}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: status=%d", rec.Code)
	}

	// Missing person -> 404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/people/99", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing person: status=%d", rec.Code)
	}

	// Unsupported method -> 405 + Allow
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/people", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") == "" {
		t.Fatalf("405 check: status=%d allow=%q", rec.Code, rec.Header().Get("Allow"))
	}

	// Delete person -> 204
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/people/1", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api/people/1: status=%d", rec.Code)
	}
}
