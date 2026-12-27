package repo

import (
	"context"
	"encoding/json"
	"sort"
	"sync"

	"health-dashboard/internal/model"
)

// Memory is the local and test store. Values are copied on the way in and out.
type Memory struct {
	mu        sync.Mutex
	programme *model.Programme
	sessions  map[string]model.Session
	hearts    map[string]model.HeartLog
	runs      model.RunLog
	active    string
}

func NewMemory() *Memory {
	return &Memory{sessions: map[string]model.Session{}, hearts: map[string]model.HeartLog{}}
}

func clone[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return out
}

func (m *Memory) LoadProgramme(ctx context.Context) (model.Programme, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.programme == nil {
		return model.Programme{}, ErrNotFound
	}
	return clone(*m.programme), nil
}

func (m *Memory) SaveProgramme(ctx context.Context, p model.Programme) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.programme != nil && m.programme.Generation != p.Generation {
		return ErrConflict
	}
	p.Generation++
	c := clone(p)
	m.programme = &c
	return nil
}

func (m *Memory) LoadSession(ctx context.Context, id string) (model.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return model.Session{}, ErrNotFound
	}
	return clone(s), nil
}

func (m *Memory) SaveSession(ctx context.Context, s model.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.sessions[s.ID]; ok && cur.Generation != s.Generation {
		return ErrConflict
	}
	s.Generation++
	m.sessions[s.ID] = clone(s)
	return nil
}

func (m *Memory) DeleteSession(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, id)
	delete(m.hearts, id)
	return nil
}

func (m *Memory) ListSessions(ctx context.Context) ([]model.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, clone(s))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date == out[j].Date {
			return out[i].ID > out[j].ID
		}
		return out[i].Date > out[j].Date
	})
	return out, nil
}

func (m *Memory) LoadHeart(ctx context.Context, sessionID string) (model.HeartLog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	log, ok := m.hearts[sessionID]
	if !ok {
		return model.HeartLog{}, ErrNotFound
	}
	return clone(log), nil
}

func (m *Memory) SaveHeart(ctx context.Context, log model.HeartLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hearts[log.SessionID].Generation != log.Generation {
		return ErrConflict
	}
	log.Generation++
	m.hearts[log.SessionID] = clone(log)
	return nil
}

func (m *Memory) DeleteHeart(ctx context.Context, sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.hearts, sessionID)
	return nil
}

func (m *Memory) LoadRuns(ctx context.Context) (model.RunLog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runs.Generation == 0 {
		return model.RunLog{}, ErrNotFound
	}
	return clone(m.runs), nil
}

func (m *Memory) SaveRuns(ctx context.Context, log model.RunLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runs.Generation != log.Generation {
		return ErrConflict
	}
	log.Generation++
	m.runs = clone(log)
	return nil
}

func (m *Memory) ActiveID(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active, nil
}

func (m *Memory) SetActive(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.active = id
	return nil
}
