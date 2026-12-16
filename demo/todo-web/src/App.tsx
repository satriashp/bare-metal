import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";

import { api, ApiError, MAX_TEXT_LENGTH, type Todo, type TodoPatch } from "./api";
import { addTodo, applyFilter, FILTERS, itemsLeftLabel, removeTodo, replaceTodo, type Filter } from "./todos";

type LoadState = "loading" | "ready" | "failed";

function message(err: unknown): string {
  return err instanceof ApiError ? err.message : "Something went wrong.";
}

export default function App() {
  const [todos, setTodos] = useState<Todo[]>([]);
  const [loadState, setLoadState] = useState<LoadState>("loading");
  const [filter, setFilter] = useState<Filter>("all");
  const [error, setError] = useState<string | null>(null);
  // Ids with a request in flight, so their controls can be disabled.
  const [busy, setBusy] = useState<Set<number>>(new Set());

  const load = useCallback(async () => {
    setLoadState("loading");
    try {
      setTodos(await api.list());
      setLoadState("ready");
      setError(null);
    } catch (err) {
      setLoadState("failed");
      setError(message(err));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const markBusy = (id: number, on: boolean) =>
    setBusy((prev) => {
      const next = new Set(prev);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });

  // Runs one request for a todo, disabling its controls meanwhile.
  // Returns false if the request failed (the error banner is shown).
  const withTodo = async (id: number, fn: () => Promise<void>): Promise<boolean> => {
    markBusy(id, true);
    try {
      await fn();
      setError(null);
      return true;
    } catch (err) {
      setError(message(err));
      // The todo may have been deleted elsewhere; resync the list.
      if (err instanceof ApiError && err.status === 404) {
        setTodos((prev) => removeTodo(prev, id));
      }
      return false;
    } finally {
      markBusy(id, false);
    }
  };

  const create = async (text: string): Promise<boolean> => {
    try {
      const created = await api.create(text);
      setTodos((prev) => addTodo(prev, created));
      setError(null);
      return true;
    } catch (err) {
      setError(message(err));
      return false;
    }
  };

  const update = (id: number, patch: TodoPatch) =>
    withTodo(id, async () => {
      const updated = await api.update(id, patch);
      setTodos((prev) => replaceTodo(prev, updated));
    });

  const remove = (id: number) =>
    withTodo(id, async () => {
      await api.remove(id);
      setTodos((prev) => removeTodo(prev, id));
    });

  // todo-core has no bulk endpoint, so delete completed todos one by one.
  const clearCompleted = async () => {
    await Promise.all(todos.filter((t) => t.done).map((t) => remove(t.id)));
  };

  const visible = applyFilter(todos, filter);
  const doneCount = todos.filter((t) => t.done).length;

  return (
    <main className="app">
      <header>
        <h1>Todos</h1>
      </header>

      <NewTodoForm onCreate={create} disabled={loadState !== "ready"} />

      {error && (
        <div className="banner" role="alert">
          <span>{error}</span>
          {loadState === "failed" ? (
            <button type="button" onClick={() => void load()}>
              Retry
            </button>
          ) : (
            <button type="button" aria-label="Dismiss" onClick={() => setError(null)}>
              ×
            </button>
          )}
        </div>
      )}

      <section className="card">
        {loadState === "loading" && <p className="empty">Loading…</p>}

        {loadState === "ready" && (
          <>
            {visible.length === 0 ? (
              <p className="empty">
                {todos.length === 0 ? "Nothing to do yet. Add your first todo above." : "No todos match this filter."}
              </p>
            ) : (
              <ul className="list">
                {visible.map((todo) => (
                  <TodoItem
                    key={todo.id}
                    todo={todo}
                    busy={busy.has(todo.id)}
                    onUpdate={(patch) => update(todo.id, patch)}
                    onDelete={() => void remove(todo.id)}
                  />
                ))}
              </ul>
            )}

            {todos.length > 0 && (
              <footer className="toolbar">
                <span className="count">{itemsLeftLabel(todos)}</span>
                <nav className="filters" aria-label="Filter todos">
                  {FILTERS.map((f) => (
                    <button
                      key={f.value}
                      type="button"
                      className={filter === f.value ? "active" : undefined}
                      aria-pressed={filter === f.value}
                      onClick={() => setFilter(f.value)}
                    >
                      {f.label}
                    </button>
                  ))}
                </nav>
                <button type="button" className="link" disabled={doneCount === 0} onClick={() => void clearCompleted()}>
                  Clear completed
                </button>
              </footer>
            )}
          </>
        )}
      </section>

      <p className="hint">Double-click a todo to edit it.</p>
    </main>
  );
}

function NewTodoForm({ onCreate, disabled }: { onCreate: (text: string) => Promise<boolean>; disabled: boolean }) {
  const [text, setText] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const trimmed = text.trim();
    if (!trimmed || submitting) return;
    setSubmitting(true);
    if (await onCreate(trimmed)) setText("");
    setSubmitting(false);
  };

  return (
    <form className="new-todo" onSubmit={(e) => void submit(e)}>
      <input
        aria-label="New todo"
        placeholder="What needs to be done?"
        value={text}
        maxLength={MAX_TEXT_LENGTH}
        onChange={(e) => setText(e.target.value)}
        disabled={disabled}
        autoFocus
      />
      <button type="submit" disabled={disabled || submitting || !text.trim()}>
        Add
      </button>
    </form>
  );
}

interface TodoItemProps {
  todo: Todo;
  busy: boolean;
  onUpdate: (patch: TodoPatch) => Promise<boolean>;
  onDelete: () => void;
}

function TodoItem({ todo, busy, onUpdate, onDelete }: TodoItemProps) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(todo.text);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (editing) inputRef.current?.select();
  }, [editing]);

  const startEdit = () => {
    if (busy) return;
    setDraft(todo.text);
    setEditing(true);
  };

  // Enter saves and disables the input, which then blurs; without this guard
  // the blur would send the same PATCH a second time.
  const committing = useRef(false);

  const commit = async () => {
    if (committing.current) return;
    committing.current = true;
    try {
      await save();
    } finally {
      committing.current = false;
    }
  };

  const save = async () => {
    const trimmed = draft.trim();
    if (!trimmed) {
      // An emptied todo is a delete, like most todo apps.
      setEditing(false);
      onDelete();
      return;
    }
    if (trimmed === todo.text) {
      setEditing(false);
      return;
    }
    // Stay in edit mode on failure so the user does not lose their text.
    if (await onUpdate({ text: trimmed })) setEditing(false);
  };

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter") void commit();
    if (e.key === "Escape") setEditing(false);
  };

  return (
    <li className={`item${todo.done ? " done" : ""}${busy ? " busy" : ""}`}>
      <input
        type="checkbox"
        aria-label={todo.done ? `Mark "${todo.text}" as not done` : `Mark "${todo.text}" as done`}
        checked={todo.done}
        disabled={busy || editing}
        onChange={(e) => void onUpdate({ done: e.target.checked })}
      />
      {editing ? (
        <input
          ref={inputRef}
          className="edit"
          aria-label="Edit todo"
          value={draft}
          maxLength={MAX_TEXT_LENGTH}
          disabled={busy}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={onKeyDown}
          onBlur={() => void commit()}
        />
      ) : (
        <span className="text" onDoubleClick={startEdit} title="Double-click to edit">
          {todo.text}
        </span>
      )}
      <button type="button" className="delete" aria-label={`Delete "${todo.text}"`} disabled={busy} onClick={onDelete}>
        ×
      </button>
    </li>
  );
}
