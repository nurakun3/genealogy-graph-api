package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"

	"genealogy/docs"
	"genealogy/internal/graph"
)

type Service interface {
	graph.Reader
	SavePerson(context.Context, int64, string) (graph.Person, error)
	SaveRelationship(context.Context, int64, int64, int64) (graph.Relationship, error)
	DeletePerson(context.Context, int64) error
	DeleteRelationship(context.Context, int64) error
}
type personInput struct {
	Name string `json:"name"`
}
type personOutput struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type edgeInput struct {
	ParentID int64 `json:"parent_id"`
	ChildID  int64 `json:"child_id"`
}
type edgeOutput struct {
	ID int64 `json:"id"`
	edgeInput
}

func personDTO(p graph.Person) personOutput { return personOutput{p.ID, p.Name} }
func edgeDTO(e graph.Relationship) edgeOutput {
	return edgeOutput{e.ID, edgeInput{e.ParentID, e.ChildID}}
}
func convert[T, U any](items []T, dto func(T) U) []U {
	out := make([]U, len(items))
	for i, item := range items {
		out[i] = dto(item)
	}
	return out
}

type handler func(http.ResponseWriter, *http.Request) error

func (h handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h(w, r); err != nil {
		writeError(w, err)
	}
}

var errMethod = errors.New("метод не поддерживается")

func writeError(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	message := "внутренняя ошибка сервера"
	switch {
	case errors.Is(err, graph.ErrInvalid):
		code = 400
		message = err.Error()
	case errors.Is(err, graph.ErrMissing):
		code = 404
		message = err.Error()
	case errors.Is(err, errMethod):
		code = 405
		message = err.Error()
	default:
		log.Printf("ошибка API: %v", err)
	}
	jsonBody(w, code, map[string]string{"error": message})
}
func jsonBody(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("запись ответа: %v", err)
	}
}
func idParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, graph.Invalid("id должен быть положительным целым числом")
	}
	return id, nil
}
func decode[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var input *T
	var empty T
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil || input == nil {
		return empty, graph.Invalid("ожидается JSON-объект с полями из документации (до 32 КиБ)")
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return empty, graph.Invalid("в теле должен быть один JSON-объект")
	}
	return *input, nil
}
func methods(mux *http.ServeMux, path, allow string) {
	mux.Handle(path, handler(func(w http.ResponseWriter, _ *http.Request) error { w.Header().Set("Allow", allow); return errMethod }))
}

func New(s Service) http.Handler {
	mux := http.NewServeMux()
	docs.Register(mux)
	mount(mux, "/api/people", s.People, s.Person, s.DeletePerson, personDTO, func(ctx context.Context, id int64, p personInput) (graph.Person, error) {
		return s.SavePerson(ctx, id, p.Name)
	})
	mount(mux, "/api/relationships", s.Relationships, s.Relationship, s.DeleteRelationship, edgeDTO, func(ctx context.Context, id int64, e edgeInput) (graph.Relationship, error) {
		return s.SaveRelationship(ctx, id, e.ParentID, e.ChildID)
	})
	for _, kind := range []graph.Kin{graph.Parents, graph.Children, graph.Ancestors} {
		path := "/api/people/{id}/" + string(kind)
		methods(mux, path, "GET, HEAD")
		mux.Handle("GET "+path, handler(func(w http.ResponseWriter, r *http.Request) error {
			id, err := idParam(r)
			if err != nil {
				return err
			}
			people, err := s.Relatives(r.Context(), id, kind)
			if err != nil {
				return err
			}
			jsonBody(w, 200, convert(people, personDTO))
			return nil
		}))
	}
	mux.Handle("/", handler(func(http.ResponseWriter, *http.Request) error { return graph.ErrMissing }))
	return mux
}

func mount[T interface{ ResourceID() int64 }, Input, Output any](mux *http.ServeMux, path string,
	all func(context.Context) ([]T, error), one func(context.Context, int64) (T, error),
	remove func(context.Context, int64) error, dto func(T) Output,
	save func(context.Context, int64, Input) (T, error)) {
	item := path + "/{id}"
	methods(mux, path, "GET, HEAD, POST")
	methods(mux, item, "GET, HEAD, PUT, DELETE")
	mux.Handle("GET "+path, handler(func(w http.ResponseWriter, r *http.Request) error {
		values, err := all(r.Context())
		if err != nil {
			return err
		}
		jsonBody(w, 200, convert(values, dto))
		return nil
	}))
	mux.Handle("GET "+item, handler(func(w http.ResponseWriter, r *http.Request) error {
		id, err := idParam(r)
		if err != nil {
			return err
		}
		value, err := one(r.Context(), id)
		if err != nil {
			return err
		}
		jsonBody(w, 200, dto(value))
		return nil
	}))
	write := handler(func(w http.ResponseWriter, r *http.Request) error {
		var id int64
		var err error
		if r.Method == http.MethodPut {
			id, err = idParam(r)
			if err != nil {
				return err
			}
		}
		input, err := decode[Input](w, r)
		if err != nil {
			return err
		}
		value, err := save(r.Context(), id, input)
		if err != nil {
			return err
		}
		status := 200
		if id == 0 {
			w.Header().Set("Location", fmt.Sprintf("%s/%d", path, value.ResourceID()))
			status = 201
		}
		jsonBody(w, status, dto(value))
		return nil
	})
	mux.Handle("POST "+path, write)
	mux.Handle("PUT "+item, write)
	mux.Handle("DELETE "+item, handler(func(w http.ResponseWriter, r *http.Request) error {
		id, err := idParam(r)
		if err != nil {
			return err
		}
		if err := remove(r.Context(), id); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}))
}
