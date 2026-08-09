package hub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yan5xu/codex-loom/internal/store"
)

func TestListAndAdoptExistingThreadWithoutMutatingIt(t *testing.T) {
	logPath := installFakeSharedCodexHost(t)
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := testHub(st)
	defer h.Shutdown()

	threads, err := h.ListAdoptableThreads("Promote", 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := findAdoptionCandidate(t, threads, "thr-adoptable"); !got.Adoptable || got.Status != "idle" || got.ModelProvider != "openai" {
		t.Fatalf("adoptable Thread = %#v", got)
	}
	if got := findAdoptionCandidate(t, threads, "thr-active"); got.Adoptable || !strings.Contains(got.UnavailableWhy, "active Turn") {
		t.Fatalf("active Thread = %#v", got)
	}
	if got := findAdoptionCandidate(t, threads, "thr-ephemeral"); got.Adoptable || !strings.Contains(got.UnavailableWhy, "not durable") {
		t.Fatalf("ephemeral Thread = %#v", got)
	}

	h.mu.Lock()
	h.agents["agent-bound"] = &Agent{
		ID: "agent-bound", Name: "already-owned", Cwd: "/tmp/bound", ThreadID: "thr-bound",
		Status: "idle", CreatedAt: now(), UpdatedAt: now(),
	}
	h.mu.Unlock()
	threads, err = h.ListAdoptableThreads("", 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := findAdoptionCandidate(t, threads, "thr-bound"); got.Adoptable || got.BoundAgentID != "agent-bound" || !strings.Contains(got.UnavailableWhy, "already bound") {
		t.Fatalf("bound Thread = %#v", got)
	}

	view, err := h.AdoptAgent(AdoptAgentParams{
		Name: "promi-owner", Cwd: "/tmp/stable-promote", ThreadID: "thr-adoptable",
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.Name != "promi-owner" || view.ThreadID != "thr-adoptable" || view.Cwd != "/tmp/stable-promote" {
		t.Fatalf("adopted Agent = %#v", view.Agent)
	}
	if view.Status != "idle" || view.ProcessAlive || view.CurrentTurnID != "" {
		t.Fatalf("adoption started runtime work: %#v", view)
	}
	h.mu.Lock()
	_, runtimeCreated := h.runtimes[view.ID]
	h.mu.Unlock()
	if runtimeCreated {
		t.Fatal("adoption created a runtime")
	}

	var persisted map[string]*Agent
	if err := st.LoadAgents(&persisted); err != nil {
		t.Fatal(err)
	}
	if persisted[view.ID] == nil || persisted[view.ID].ThreadID != "thr-adoptable" {
		t.Fatalf("persisted Agents = %#v", persisted)
	}
	if _, err := h.AdoptAgent(AdoptAgentParams{Name: "duplicate", Cwd: "/tmp", ThreadID: "thr-adoptable"}); err == nil {
		t.Fatal("duplicate Thread adoption succeeded")
	}
	if _, err := h.AdoptAgent(AdoptAgentParams{Name: "active", Cwd: "/tmp", ThreadID: "thr-active"}); err == nil || !strings.Contains(err.Error(), "active Turn") {
		t.Fatalf("active Thread adoption error = %v", err)
	}
	if _, err := h.AdoptAgent(AdoptAgentParams{Name: "missing", Cwd: "/tmp", ThreadID: "thr-missing"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing Thread adoption error = %v", err)
	}

	requests, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutation := range []string{"thread/start", "thread/resume", "thread/name/set", "thread/archive", "thread/fork"} {
		if strings.Contains(string(requests), `"method":"`+mutation+`"`) {
			t.Fatalf("adoption mutated the source Thread through %s:\n%s", mutation, requests)
		}
	}
}

func TestAdoptAgentRollsBackRegistryOnPersistenceFailure(t *testing.T) {
	installFakeSharedCodexHost(t)
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := testHub(st)
	defer h.Shutdown()
	if _, err := h.ListAdoptableThreads("", 1); err != nil {
		t.Fatal(err)
	}
	registry := filepath.Join(st.Dir(), "agents.json")
	if err := os.Mkdir(registry, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := h.AdoptAgent(AdoptAgentParams{Name: "promi-owner", Cwd: "/tmp/stable", ThreadID: "thr-adoptable"}); err == nil {
		t.Fatal("adoption succeeded despite registry persistence failure")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.resolveLocked("promi-owner") != nil {
		t.Fatal("failed adoption left a partial Agent in memory")
	}
}

func findAdoptionCandidate(t *testing.T, threads []AdoptableThread, threadID string) AdoptableThread {
	t.Helper()
	for _, thread := range threads {
		if thread.ID == threadID {
			return thread
		}
	}
	t.Fatalf("Thread %s missing from candidates: %#v", threadID, threads)
	return AdoptableThread{}
}
