import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ThreadAdoptionPicker } from "./ThreadAdoptionPicker";
import type { AdoptableThread } from "./types";

const threads: AdoptableThread[] = [
  {
    id: "thr-idle",
    name: "Promote Phase 2",
    cwd: "/workspace/promote",
    preview: "Implement IDL changes",
    modelProvider: "openai",
    status: "idle",
    createdAt: 1786200000,
    updatedAt: 1786260000,
    adoptable: true,
  },
  {
    id: "thr-active",
    name: "Still running",
    cwd: "/workspace/active",
    modelProvider: "openai",
    status: "active",
    createdAt: 1786200000,
    updatedAt: 1786260001,
    adoptable: false,
    unavailableWhy: "it has an active Turn",
  },
];

afterEach(cleanup);

describe("ThreadAdoptionPicker", () => {
  it("selects only available Threads and explains blocked candidates", () => {
    const onSelect = vi.fn();
    render(<ThreadAdoptionPicker search="" onSearchChange={() => {}} threads={threads} selectedThreadId="" loading={false} error="" onSelect={onSelect} />);

    const idle = screen.getByRole("button", { name: /Promote Phase 2/ });
    const active = screen.getByRole("button", { name: /Still running/ });
    expect(active).toBeDisabled();
    expect(screen.getByText("it has an active Turn")).toBeInTheDocument();
    fireEvent.click(active);
    expect(onSelect).not.toHaveBeenCalled();
    fireEvent.click(idle);
    expect(onSelect).toHaveBeenCalledWith(threads[0]);
  });

  it("forwards search text and renders loading and errors explicitly", () => {
    const onSearchChange = vi.fn();
    const { rerender } = render(<ThreadAdoptionPicker search="" onSearchChange={onSearchChange} threads={[]} selectedThreadId="" loading error="" onSelect={() => {}} />);
    expect(screen.getByText("Loading Threads")).toBeInTheDocument();
    fireEvent.change(screen.getByPlaceholderText("Thread title"), { target: { value: "Promote" } });
    expect(onSearchChange).toHaveBeenCalledWith("Promote");

    rerender(<ThreadAdoptionPicker search="Promote" onSearchChange={onSearchChange} threads={[]} selectedThreadId="" loading={false} error="CodexHost unavailable" onSelect={() => {}} />);
    expect(screen.getByText("CodexHost unavailable")).toBeInTheDocument();
  });

  it("keeps long Thread metadata inside the picker width", () => {
    const longThread = {
      ...threads[0],
      id: `thr-${"x".repeat(500)}`,
      name: "A very long Thread title ".repeat(200),
      cwd: `/workspace/${"deep-directory/".repeat(200)}`,
    };
    const { container } = render(<ThreadAdoptionPicker search="" onSearchChange={() => {}} threads={[longThread]} selectedThreadId={longThread.id} loading={false} error="" onSelect={() => {}} />);

    expect(container.firstElementChild).toHaveClass("min-w-0");
    expect(screen.getByLabelText("Local Codex Threads")).toHaveClass("min-w-0", "overflow-x-hidden");
    expect(screen.getByRole("button", { name: /A very long Thread title/ })).toHaveClass("min-w-0", "overflow-hidden");
    expect(screen.getByTitle(longThread.id)).toHaveClass("max-w-full", "truncate");
  });
});
