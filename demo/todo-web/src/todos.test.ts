import { describe, expect, it } from "vitest";

import { errorMessage, type Todo } from "./api";
import { addTodo, applyFilter, itemsLeftLabel, removeTodo, replaceTodo } from "./todos";

const todos: Todo[] = [
  { id: 3, text: "write docs", done: false },
  { id: 2, text: "buy milk", done: true },
  { id: 1, text: "deploy", done: false },
];

describe("applyFilter", () => {
  it("returns everything for all", () => {
    expect(applyFilter(todos, "all")).toEqual(todos);
  });
  it("keeps only open todos for active", () => {
    expect(applyFilter(todos, "active").map((t) => t.id)).toEqual([3, 1]);
  });
  it("keeps only finished todos for done", () => {
    expect(applyFilter(todos, "done").map((t) => t.id)).toEqual([2]);
  });
});

describe("list updates", () => {
  it("replaces a todo in place", () => {
    const next = replaceTodo(todos, { id: 2, text: "buy oat milk", done: false });
    expect(next.map((t) => t.text)).toEqual(["write docs", "buy oat milk", "deploy"]);
    expect(todos[1].text).toBe("buy milk"); // input not mutated
  });
  it("removes a todo by id", () => {
    expect(removeTodo(todos, 3).map((t) => t.id)).toEqual([2, 1]);
  });
  it("adds a new todo on top (newest first, like the API)", () => {
    expect(addTodo(todos, { id: 4, text: "new", done: false })[0].id).toBe(4);
  });
});

describe("itemsLeftLabel", () => {
  it("pluralises", () => {
    expect(itemsLeftLabel(todos)).toBe("2 items left");
    expect(itemsLeftLabel(todos.slice(0, 2))).toBe("1 item left");
    expect(itemsLeftLabel([])).toBe("0 items left");
  });
});

describe("errorMessage", () => {
  it("uses todo-core's error field", () => {
    expect(errorMessage(400, { error: "text is required" })).toBe("text is required");
  });
  it("explains gateway errors that have no JSON body", () => {
    expect(errorMessage(502, null)).toMatch(/unavailable/);
  });
  it("falls back to the status code", () => {
    expect(errorMessage(418, "nope")).toBe("Request failed (HTTP 418)");
  });
});
