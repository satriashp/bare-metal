// Package repository contains the SQL for the todos table.
package repository

import (
	"context"
	"database/sql"
	"errors"

	"todo-core/internal/models"
)

// ErrNotFound is returned when no todo has the requested id.
var ErrNotFound = errors.New("todo not found")

type TodoRepository struct {
	db *sql.DB
}

func NewTodoRepository(db *sql.DB) *TodoRepository {
	return &TodoRepository{db: db}
}

func (r *TodoRepository) List(ctx context.Context) ([]models.Todo, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, text, done FROM todos ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Non-nil empty slice so an empty table encodes as [] rather than null.
	todos := []models.Todo{}
	for rows.Next() {
		var t models.Todo
		if err := rows.Scan(&t.ID, &t.Text, &t.Done); err != nil {
			return nil, err
		}
		todos = append(todos, t)
	}
	// rows.Next returns false on both "no more rows" and "connection
	// broke mid-read"; rows.Err tells the two apart.
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return todos, nil
}

func (r *TodoRepository) Get(ctx context.Context, id int) (models.Todo, error) {
	var t models.Todo
	err := r.db.QueryRowContext(ctx,
		`SELECT id, text, done FROM todos WHERE id = $1`, id,
	).Scan(&t.ID, &t.Text, &t.Done)
	return t, notFound(err)
}

func (r *TodoRepository) Create(ctx context.Context, text string) (models.Todo, error) {
	var t models.Todo
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO todos (text) VALUES ($1) RETURNING id, text, done`, text,
	).Scan(&t.ID, &t.Text, &t.Done)
	return t, err
}

// Update changes only the fields that are non-nil.
func (r *TodoRepository) Update(ctx context.Context, id int, text *string, done *bool) (models.Todo, error) {
	var t models.Todo
	err := r.db.QueryRowContext(ctx, `
		UPDATE todos
		   SET text = COALESCE($2, text),
		       done = COALESCE($3, done)
		 WHERE id = $1
		RETURNING id, text, done`,
		id, nullString(text), nullBool(done),
	).Scan(&t.ID, &t.Text, &t.Done)
	return t, notFound(err)
}

func (r *TodoRepository) Delete(ctx context.Context, id int) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM todos WHERE id = $1`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func nullString(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func nullBool(b *bool) sql.NullBool {
	if b == nil {
		return sql.NullBool{}
	}
	return sql.NullBool{Bool: *b, Valid: true}
}
