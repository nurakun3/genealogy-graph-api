package graph

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type memoryRepo struct {
	Repository
	edges []Relationship
}

func (m *memoryRepo) WithRelationTx(_ context.Context, fn func(RelationTx) error) error {
	working := *m
	working.edges = append([]Relationship(nil), m.edges...)
	if err := fn(&working); err != nil {
		return err
	}
	m.edges = working.edges
	return nil
}
func (m *memoryRepo) Person(_ context.Context, id int64) (Person, error) {
	if id < 1 || id > 4 {
		return Person{}, ErrMissing
	}
	return Person{ID: id}, nil
}
func (m *memoryRepo) Relationships(context.Context) ([]Relationship, error) { return m.edges, nil }
func (m *memoryRepo) SaveRelationship(_ context.Context, e Relationship) (Relationship, error) {
	if e.ID == 0 {
		e.ID = int64(len(m.edges) + 1)
		m.edges = append(m.edges, e)
	} else {
		m.edges[e.ID-1] = e
	}
	return e, nil
}

func TestFamilyChain(t *testing.T) {
	ctx := context.Background()
	repo := &memoryRepo{}
	service := New(repo)
	for _, pair := range [][2]int64{{1, 2}, {2, 3}} {
		if _, err := service.SaveRelationship(ctx, 0, pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	initial := []Relationship{{1, 1, 2}, {2, 2, 3}}
	for _, tc := range []struct {
		name              string
		id, parent, child int64
		want              error
	}{
		{"duplicate", 0, 1, 2, ErrInvalid}, {"self", 0, 2, 2, ErrInvalid}, {"cycle", 0, 3, 1, ErrInvalid},
		{"missing parent", 0, 9, 2, ErrMissing}, {"missing child", 0, 1, 9, ErrMissing},
		{"update duplicate", 1, 2, 3, ErrInvalid}, {"update cycle", 1, 3, 2, ErrInvalid},
		{"missing relationship", 99, 1, 4, ErrMissing}, {"missing relationship with existing pair", 99, 1, 2, ErrMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := service.SaveRelationship(ctx, tc.id, tc.parent, tc.child)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(repo.edges, initial) {
				t.Fatalf("changed edges: %v", repo.edges)
			}
		})
	}
	// Reversing a single edge is valid once the old edge is excluded.
	updated, err := service.SaveRelationship(ctx, 1, 2, 1)
	if err != nil || updated != (Relationship{1, 2, 1}) {
		t.Fatalf("update: %+v, %v", updated, err)
	}
}
func TestInvalidName(t *testing.T) {
	for _, name := range []string{"  ", strings.Repeat("я", 201), "а\x00б"} {
		if _, err := New(&memoryRepo{}).SavePerson(context.Background(), 0, name); !errors.Is(err, ErrInvalid) {
			t.Errorf("name %q: %v", name, err)
		}
	}
}
