package hub

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// AdoptAgentParams registers an existing persistent Codex Thread as a new
// CodexLoom Agent. Adoption is metadata-only: it does not resume, rename,
// fork, archive, or otherwise mutate the source Thread.
type AdoptAgentParams struct {
	Name           string `json:"name"`
	Cwd            string `json:"cwd"`
	ThreadID       string `json:"threadId"`
	Sandbox        string `json:"sandbox"`
	ApprovalPolicy string `json:"approvalPolicy"`
	ProviderID     string `json:"providerId"`
	Model          string `json:"model"`
	Effort         string `json:"effort"`
}

// AdoptableThread is the bounded Codex Thread metadata needed by the adoption
// picker. Bound or currently unsafe Threads remain visible with an explicit
// reason so the Owner can understand why they cannot be selected.
type AdoptableThread struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	Cwd            string `json:"cwd"`
	Preview        string `json:"preview,omitempty"`
	ModelProvider  string `json:"modelProvider"`
	Status         string `json:"status"`
	CreatedAt      int64  `json:"createdAt"`
	UpdatedAt      int64  `json:"updatedAt"`
	Adoptable      bool   `json:"adoptable"`
	UnavailableWhy string `json:"unavailableWhy,omitempty"`
	BoundAgentID   string `json:"boundAgentId,omitempty"`
	BoundAgentName string `json:"boundAgentName,omitempty"`
}

type codexThreadMetadata struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Cwd           string `json:"cwd"`
	Preview       string `json:"preview"`
	ModelProvider string `json:"modelProvider"`
	Ephemeral     bool   `json:"ephemeral"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
	Status        struct {
		Type string `json:"type"`
	} `json:"status"`
}

type threadAgentBinding struct {
	ID   string
	Name string
}

func (h *Hub) ListAdoptableThreads(search string, limit int) ([]AdoptableThread, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	host, err := h.ensureCodexHost()
	if err != nil {
		return nil, err
	}
	params := map[string]any{
		"archived":      false,
		"limit":         limit,
		"sortKey":       "recency_at",
		"sortDirection": "desc",
	}
	if search = strings.TrimSpace(search); search != "" {
		params["searchTerm"] = search
	}
	raw, err := host.client.Request("thread/list", params, 20*time.Second)
	if err != nil {
		return nil, errf(500, "list Codex Threads: %s", err)
	}
	var response struct {
		Data []codexThreadMetadata `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, errf(500, "decode Codex Thread list: %s", err)
	}

	h.mu.Lock()
	bound := make(map[string]threadAgentBinding, len(h.agents))
	for _, agent := range h.agents {
		if threadID := strings.TrimSpace(agent.ThreadID); threadID != "" {
			bound[threadID] = threadAgentBinding{ID: agent.ID, Name: agent.Name}
		}
	}
	h.mu.Unlock()

	threads := make([]AdoptableThread, 0, len(response.Data))
	for _, thread := range response.Data {
		thread.ID = strings.TrimSpace(thread.ID)
		if thread.ID == "" {
			continue
		}
		binding, isBound := bound[thread.ID]
		var bindingRef *threadAgentBinding
		if isBound {
			bindingRef = &binding
		}
		candidate := adoptionCandidate(thread, bindingRef)
		threads = append(threads, candidate)
	}
	return threads, nil
}

func (h *Hub) AdoptAgent(p AdoptAgentParams) (AgentView, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Cwd = strings.TrimSpace(p.Cwd)
	p.ThreadID = strings.TrimSpace(p.ThreadID)
	if p.Name == "" || p.Cwd == "" || p.ThreadID == "" {
		return AgentView{}, errf(400, "name, cwd, and threadId are required")
	}
	if !filepath.IsAbs(p.Cwd) {
		return AgentView{}, errf(400, "cwd must be an absolute path")
	}
	if err := h.checkAdoptionConflicts(p.Name, p.ThreadID); err != nil {
		return AgentView{}, err
	}

	host, err := h.ensureCodexHost()
	if err != nil {
		return AgentView{}, err
	}
	raw, err := host.client.Request("thread/read", map[string]any{
		"threadId": p.ThreadID, "includeTurns": false,
	}, 20*time.Second)
	if err != nil {
		return AgentView{}, errf(404, "Codex Thread %q was not found or cannot be read: %s", p.ThreadID, err)
	}
	var response struct {
		Thread codexThreadMetadata `json:"thread"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return AgentView{}, errf(500, "decode Codex Thread %q: %s", p.ThreadID, err)
	}
	thread := response.Thread
	if strings.TrimSpace(thread.ID) != p.ThreadID {
		return AgentView{}, errf(502, "Codex returned Thread %q while verifying %q", thread.ID, p.ThreadID)
	}
	if reason := threadAdoptionBlockReason(thread, nil); reason != "" {
		return AgentView{}, errf(409, "cannot adopt Codex Thread %q: %s", p.ThreadID, reason)
	}
	threadProvider := normalizePublicProviderID(thread.ModelProvider)
	requestedProvider := normalizePublicProviderID(p.ProviderID)
	if requestedProvider != threadProvider {
		return AgentView{}, errf(409, "Codex Thread %q uses Provider %q; adopt it with --provider %s, then use the Provider switch operation if needed", p.ThreadID, threadProvider, threadProvider)
	}

	create, err := h.normalizeNewAgentParams(CreateParams{
		Name: p.Name, Cwd: p.Cwd, Sandbox: p.Sandbox, ApprovalPolicy: p.ApprovalPolicy,
		ProviderID: p.ProviderID, Model: p.Model, Effort: p.Effort,
	})
	if err != nil {
		return AgentView{}, err
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.checkAdoptionConflictsLocked(create.Name, p.ThreadID); err != nil {
		return AgentView{}, err
	}
	id := newAgentID()
	meta := &Agent{
		ID: id, Name: create.Name, Cwd: create.Cwd, ThreadID: p.ThreadID,
		Sandbox: create.Sandbox, ApprovalPolicy: create.ApprovalPolicy,
		ProviderID: create.ProviderID, Model: create.Model, Effort: create.Effort,
		Status: "idle", CreatedAt: now(), UpdatedAt: now(),
	}
	h.agents[id] = meta
	h.seqs[id] = h.st.LastSeq(id)
	if err := h.persistAgentsLocked(); err != nil {
		delete(h.agents, id)
		delete(h.seqs, id)
		return AgentView{}, errf(500, "save adopted agent: %s", err)
	}
	h.emitLocked(id, "loom/agent-adopted", map[string]any{
		"id": id, "name": meta.Name, "cwd": meta.Cwd, "threadId": meta.ThreadID,
		"providerId": meta.ProviderID, "sourceThreadCwd": thread.Cwd,
	})
	h.emitStatusLocked(meta, meta.Status)
	return h.viewLocked(meta), nil
}

func adoptionCandidate(thread codexThreadMetadata, bound *threadAgentBinding) AdoptableThread {
	provider := normalizePublicProviderID(thread.ModelProvider)
	candidate := AdoptableThread{
		ID: strings.TrimSpace(thread.ID), Name: strings.TrimSpace(thread.Name),
		Cwd: strings.TrimSpace(thread.Cwd), Preview: strings.TrimSpace(thread.Preview),
		ModelProvider: provider, Status: strings.TrimSpace(thread.Status.Type),
		CreatedAt: thread.CreatedAt, UpdatedAt: thread.UpdatedAt,
	}
	candidate.UnavailableWhy = threadAdoptionBlockReason(thread, bound)
	candidate.Adoptable = candidate.UnavailableWhy == ""
	if bound != nil {
		candidate.BoundAgentID = bound.ID
		candidate.BoundAgentName = bound.Name
	}
	return candidate
}

func threadAdoptionBlockReason(thread codexThreadMetadata, bound *threadAgentBinding) string {
	if bound != nil {
		return fmt.Sprintf("already bound to Agent %q", bound.Name)
	}
	if thread.Ephemeral {
		return "ephemeral Threads are not durable"
	}
	switch strings.TrimSpace(thread.Status.Type) {
	case "idle", "notLoaded":
		return ""
	case "active":
		return "it has an active Turn"
	case "systemError":
		return "its runtime is in systemError"
	case "":
		return "Codex did not report a runtime status"
	default:
		return fmt.Sprintf("unsupported runtime status %q", thread.Status.Type)
	}
}

func (h *Hub) checkAdoptionConflicts(name, threadID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.checkAdoptionConflictsLocked(name, threadID)
}

func (h *Hub) checkAdoptionConflictsLocked(name, threadID string) error {
	if h.resolveLocked(name) != nil {
		return errf(409, "agent %q already exists", name)
	}
	for _, existing := range h.agents {
		if existing.ThreadID == threadID {
			return errf(409, "thread %q is already bound to agent %q", threadID, existing.Name)
		}
	}
	return nil
}
