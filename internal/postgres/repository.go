package postgres

import (
	"context"
	"errors"

	"genealogy/internal/graph"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type queries interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}
type reader struct{ db queries }
type Repository struct {
	reader
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository { return &Repository{reader{pool}, pool} }

func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return graph.ErrMissing
	}
	return err
}
func personRow(row pgx.Row) (graph.Person, error) {
	var p graph.Person
	err := row.Scan(&p.ID, &p.Name)
	return p, missing(err)
}
func edgeRow(row pgx.Row) (graph.Relationship, error) {
	var e graph.Relationship
	err := row.Scan(&e.ID, &e.ParentID, &e.ChildID)
	return e, missing(err)
}
func list[T any](ctx context.Context, db queries, q string, args ...any) ([]T, error) {
	rows, err := db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[T])
}
func (r reader) People(ctx context.Context) ([]graph.Person, error) {
	return list[graph.Person](ctx, r.db, "SELECT id,name FROM people ORDER BY id")
}
func (r reader) Person(ctx context.Context, id int64) (graph.Person, error) {
	return personRow(r.db.QueryRow(ctx, "SELECT id,name FROM people WHERE id=$1", id))
}
func (r reader) Relationship(ctx context.Context, id int64) (graph.Relationship, error) {
	return edgeRow(r.db.QueryRow(ctx, "SELECT id,parent_id,child_id FROM relationships WHERE id=$1", id))
}
func (r reader) Relationships(ctx context.Context) ([]graph.Relationship, error) {
	return list[graph.Relationship](ctx, r.db, "SELECT id,parent_id,child_id FROM relationships ORDER BY id")
}
func (r *Repository) SavePerson(ctx context.Context, p graph.Person) (graph.Person, error) {
	if p.ID == 0 {
		return personRow(r.db.QueryRow(ctx, "INSERT INTO people(name) VALUES($1) RETURNING id,name", p.Name))
	}
	return personRow(r.db.QueryRow(ctx, "UPDATE people SET name=$1 WHERE id=$2 RETURNING id,name", p.Name, p.ID))
}
func deleted(tag pgconn.CommandTag, err error) error {
	if err == nil && tag.RowsAffected() == 0 {
		return graph.ErrMissing
	}
	return err
}
func (r *Repository) DeletePerson(ctx context.Context, id int64) error {
	return deleted(r.pool.Exec(ctx, "DELETE FROM people WHERE id=$1", id))
}
func (r *Repository) DeleteRelationship(ctx context.Context, id int64) error {
	return deleted(r.pool.Exec(ctx, "DELETE FROM relationships WHERE id=$1", id))
}

type relationTx struct{ reader }

func (t relationTx) SaveRelationship(ctx context.Context, e graph.Relationship) (graph.Relationship, error) {
	if e.ID == 0 {
		return edgeRow(t.db.QueryRow(ctx, "INSERT INTO relationships(parent_id,child_id) VALUES($1,$2) RETURNING id,parent_id,child_id", e.ParentID, e.ChildID))
	}
	return edgeRow(t.db.QueryRow(ctx, "UPDATE relationships SET parent_id=$1,child_id=$2 WHERE id=$3 RETURNING id,parent_id,child_id", e.ParentID, e.ChildID, e.ID))
}
func (r *Repository) WithRelationTx(ctx context.Context, fn func(graph.RelationTx) error) error {
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		// Keep the people present through commit. Serialize graph edits before reading its edges.
		if _, err := tx.Exec(ctx, "LOCK TABLE people IN SHARE MODE"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "LOCK TABLE relationships IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		return fn(relationTx{reader{tx}})
	})
}

func (r *Repository) Relatives(ctx context.Context, id int64, kind graph.Kin) ([]graph.Person, error) {
	var q string
	switch kind {
	case graph.Parents:
		q = "SELECT p.id,p.name FROM people p JOIN relationships r ON p.id=r.parent_id WHERE r.child_id=$1 ORDER BY p.id"
	case graph.Children:
		q = "SELECT p.id,p.name FROM people p JOIN relationships r ON p.id=r.child_id WHERE r.parent_id=$1 ORDER BY p.id"
	case graph.Ancestors:
		q = `WITH RECURSIVE ancestors(id) AS (
 SELECT parent_id FROM relationships WHERE child_id=$1
 UNION
 SELECT r.parent_id FROM relationships r JOIN ancestors a ON r.child_id=a.id
 ) SELECT p.id,p.name FROM people p JOIN ancestors a ON a.id=p.id ORDER BY p.id`
	default:
		return nil, graph.Invalid("неизвестный вид родства")
	}
	var result []graph.Person
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if _, err := (reader{tx}).Person(ctx, id); err != nil {
			return err
		}
		var err error
		result, err = list[graph.Person](ctx, tx, q, id)
		return err
	})
	return result, err
}
