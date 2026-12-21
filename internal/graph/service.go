package graph

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

var ErrMissing = errors.New("запись не найдена")
var ErrInvalid = errors.New("некорректные данные")

func Invalid(message string) error { return fmt.Errorf("%w: %s", ErrInvalid, message) }

type Person struct {
	ID   int64
	Name string
}
type Relationship struct{ ID, ParentID, ChildID int64 }
type Kin string

const (
	Parents   Kin = "parents"
	Children  Kin = "children"
	Ancestors Kin = "ancestors"
)

type Reader interface {
	People(context.Context) ([]Person, error)
	Person(context.Context, int64) (Person, error)
	Relationships(context.Context) ([]Relationship, error)
	Relationship(context.Context, int64) (Relationship, error)
	Relatives(context.Context, int64, Kin) ([]Person, error)
}

type RelationTx interface {
	Person(context.Context, int64) (Person, error)
	Relationships(context.Context) ([]Relationship, error)
	SaveRelationship(context.Context, Relationship) (Relationship, error)
}

type Repository interface {
	Reader
	SavePerson(context.Context, Person) (Person, error)
	DeletePerson(context.Context, int64) error
	DeleteRelationship(context.Context, int64) error
	WithRelationTx(context.Context, func(RelationTx) error) error
}

type Service struct {
	Reader
	repo Repository
}

func New(repo Repository) *Service { return &Service{Reader: repo, repo: repo} }

// An ID of zero requests a new database identity.
func (s *Service) SavePerson(ctx context.Context, id int64, name string) (Person, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 200 || strings.ContainsRune(name, 0) {
		return Person{}, Invalid("имя должно содержать от 1 до 200 символов и не содержать нулевой символ")
	}
	return s.repo.SavePerson(ctx, Person{id, name})
}
func (s *Service) DeletePerson(ctx context.Context, id int64) error {
	return s.repo.DeletePerson(ctx, id)
}
func (s *Service) DeleteRelationship(ctx context.Context, id int64) error {
	return s.repo.DeleteRelationship(ctx, id)
}

func (s *Service) SaveRelationship(ctx context.Context, id, parent, child int64) (Relationship, error) {
	if parent <= 0 || child <= 0 {
		return Relationship{}, Invalid("parent_id и child_id должны быть положительными")
	}
	if parent == child {
		return Relationship{}, Invalid("человек не может быть своим родителем")
	}
	var saved Relationship
	err := s.repo.WithRelationTx(ctx, func(tx RelationTx) error {
		for _, personID := range []int64{parent, child} {
			if _, err := tx.Person(ctx, personID); err != nil {
				return fmt.Errorf("человек %d: %w", personID, err)
			}
		}
		edges, err := tx.Relationships(ctx)
		if err != nil {
			return err
		}
		children := make(map[int64][]int64)
		found := id == 0
		duplicate := false
		for _, edge := range edges {
			if edge.ID == id {
				found = true
				continue
			}
			if edge.ParentID == parent && edge.ChildID == child {
				duplicate = true
			}
			children[edge.ParentID] = append(children[edge.ParentID], edge.ChildID)
		}
		if !found {
			return ErrMissing
		}
		if duplicate {
			return Invalid("такая связь уже существует")
		}
		if reachable(children, child, parent) {
			return Invalid("связь образует цикл")
		}
		saved, err = tx.SaveRelationship(ctx, Relationship{id, parent, child})
		return err
	})
	return saved, err
}

func reachable(children map[int64][]int64, from, to int64) bool {
	seen := map[int64]bool{}
	stack := []int64{from}
	for len(stack) > 0 {
		i := len(stack) - 1
		node := stack[i]
		stack = stack[:i]
		if node == to {
			return true
		}
		if seen[node] {
			continue
		}
		seen[node] = true
		stack = append(stack, children[node]...)
	}
	return false
}

func (p Person) ResourceID() int64       { return p.ID }
func (e Relationship) ResourceID() int64 { return e.ID }
