// Pure helpers for the todo list state, kept free of React so they are
// trivially unit-testable.

import type { Todo } from "./api";

export type Filter = "all" | "active" | "done";

export const FILTERS: { value: Filter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "active", label: "Active" },
  { value: "done", label: "Completed" },
];

export function applyFilter(todos: Todo[], filter: Filter): Todo[] {
  switch (filter) {
    case "active":
      return todos.filter((t) => !t.done);
    case "done":
      return todos.filter((t) => t.done);
    default:
      return todos;
  }
}

/** Replaces the todo with the same id, keeping list order. */
export function replaceTodo(todos: Todo[], updated: Todo): Todo[] {
  return todos.map((t) => (t.id === updated.id ? updated : t));
}

export function removeTodo(todos: Todo[], id: number): Todo[] {
  return todos.filter((t) => t.id !== id);
}

/** todo-core lists newest first, so a newly created todo goes on top. */
export function addTodo(todos: Todo[], created: Todo): Todo[] {
  return [created, ...todos];
}

export function itemsLeftLabel(todos: Todo[]): string {
  const n = todos.filter((t) => !t.done).length;
  return `${n} ${n === 1 ? "item" : "items"} left`;
}
