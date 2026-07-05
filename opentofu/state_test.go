package opentofu

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func tempStatePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state.json")
}

func TestStateManager_LoadAll_Empty(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Empty(t, states)
}

func TestStateManager_AddAndGet(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ProjectState{Name: "infra", Dir: "/tmp/infra", State: "applied", Provider: "opentofu", Resources: 3, CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}
	require.NoError(t, sm.Add(state))

	got, err := sm.Get("infra")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/infra", got.Dir)
	assert.Equal(t, "applied", got.State)
	assert.Equal(t, 3, got.Resources)
}

func TestStateManager_Add_Duplicate(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ProjectState{Name: "infra", Dir: "/tmp/infra", State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}
	require.NoError(t, sm.Add(state))

	err := sm.Add(state)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestStateManager_Get_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	_, err := sm.Get("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStateManager_UpdateState(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ProjectState{Name: "infra", Dir: "/tmp/infra", State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}
	require.NoError(t, sm.Add(state))

	require.NoError(t, sm.UpdateState("infra", "empty"))

	got, err := sm.Get("infra")
	require.NoError(t, err)
	assert.Equal(t, "empty", got.State)
}

func TestStateManager_UpdateState_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	err := sm.UpdateState("nonexistent", "empty")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStateManager_Remove(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	state := ProjectState{Name: "infra", Dir: "/tmp/infra", State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}
	require.NoError(t, sm.Add(state))

	require.NoError(t, sm.Remove("infra"))

	_, err := sm.Get("infra")
	assert.Error(t, err)
}

func TestStateManager_Remove_NotFound(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))
	err := sm.Remove("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStateManager_MultipleProjects(t *testing.T) {
	sm := NewStateManagerWithPath(tempStatePath(t))

	require.NoError(t, sm.Add(ProjectState{Name: "p1", Dir: "/tmp/p1", State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}))
	require.NoError(t, sm.Add(ProjectState{Name: "p2", Dir: "/tmp/p2", State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T01:00:00Z", UpdatedAt: "2026-03-21T01:00:00Z"}))

	states, err := sm.LoadAll()
	require.NoError(t, err)
	assert.Len(t, states, 2)
}

func TestStateManager_CorruptFile(t *testing.T) {
	path := tempStatePath(t)
	dir := filepath.Dir(path)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(path, []byte("not json"), 0o644))

	sm := NewStateManagerWithPath(path)
	_, err := sm.LoadAll()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse")
}
