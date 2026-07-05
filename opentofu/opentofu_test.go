package opentofu

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fakeExecCommand(exitCode int, stdout string) func(string, ...string) *exec.Cmd {
	return func(command string, args ...string) *exec.Cmd {
		cs := []string{"-test.run=TestHelperProcess", "--", command}
		cs = append(cs, args...)
		cmd := exec.Command(os.Args[0], cs...)
		cmd.Env = append(os.Environ(),
			"GO_WANT_HELPER_PROCESS=1",
			fmt.Sprintf("GO_HELPER_EXIT_CODE=%d", exitCode),
			fmt.Sprintf("GO_HELPER_STDOUT=%s", stdout),
		)
		return cmd
	}
}

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	exitCode := 0
	if code := os.Getenv("GO_HELPER_EXIT_CODE"); code != "" {
		fmt.Sscanf(code, "%d", &exitCode)
	}
	stdout := os.Getenv("GO_HELPER_STDOUT")
	if stdout != "" {
		fmt.Fprint(os.Stdout, stdout)
	}
	os.Exit(exitCode)
}

func TestUp_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()

	// tofu init, apply, state list, output -json all succeed
	ExecCommand = fakeExecCommand(0, "")

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	tfDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tfDir, "main.tf"), []byte("# empty"), 0o644))

	config := &ProjectConfig{
		Name:        "test-infra",
		Dir:         tfDir,
		AutoApprove: true,
	}

	state, err := mgr.Up(config)
	require.NoError(t, err)
	assert.Equal(t, "test-infra", state.Name)
	assert.Equal(t, "applied", state.State)
	assert.Equal(t, "opentofu", state.Provider)
	assert.NotEmpty(t, state.CreatedAt)
	assert.NotEmpty(t, state.UpdatedAt)
}

func TestUp_DeriveNameFromDir(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "")

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	tfDir := filepath.Join(t.TempDir(), "my-project")
	require.NoError(t, os.MkdirAll(tfDir, 0o755))

	config := &ProjectConfig{
		Dir:         tfDir,
		AutoApprove: true,
	}

	state, err := mgr.Up(config)
	require.NoError(t, err)
	assert.Equal(t, "my-project", state.Name)
}

func TestUp_MissingDir(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	config := &ProjectConfig{Name: "test"}

	_, err := mgr.Up(config)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "directory is required")
}

func TestUp_WithVariables(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "")

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	tfDir := t.TempDir()

	config := &ProjectConfig{
		Name:        "test",
		Dir:         tfDir,
		Variables:   map[string]any{"region": "us-east-1", "instance_type": "t3.micro"},
		AutoApprove: true,
	}

	state, err := mgr.Up(config)
	require.NoError(t, err)
	assert.Equal(t, "test", state.Name)

	// Verify tfvars file was created
	tfvarsPath := filepath.Join(tfDir, "raise.auto.tfvars.json")
	data, err := os.ReadFile(tfvarsPath)
	require.NoError(t, err)
	assert.Contains(t, string(data), "us-east-1")
	assert.Contains(t, string(data), "t3.micro")
}

func TestUp_UpdateExisting(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "")

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	tfDir := t.TempDir()

	// First apply
	config := &ProjectConfig{Name: "test", Dir: tfDir, AutoApprove: true}
	state1, err := mgr.Up(config)
	require.NoError(t, err)

	// Second apply (update)
	state2, err := mgr.Up(config)
	require.NoError(t, err)
	assert.Equal(t, state1.CreatedAt, state2.CreatedAt)
}

func TestDestroy_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "")

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)

	tfDir := t.TempDir()
	require.NoError(t, sm.Add(ProjectState{Name: "test", Dir: tfDir, State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}))

	mgr := NewWithState(sm)
	err := mgr.Destroy("test", tfDir, nil)
	require.NoError(t, err)

	_, err = sm.Get("test")
	assert.Error(t, err)
}

func TestPlan_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "No changes. Infrastructure is up-to-date.")

	mgr := NewWithState(NewStateManagerWithPath(filepath.Join(t.TempDir(), "state.json")))
	err := mgr.Plan(t.TempDir(), nil)
	require.NoError(t, err)
}

func TestStatus_Success(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "")

	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	require.NoError(t, sm.Add(ProjectState{Name: "test", Dir: t.TempDir(), State: "applied", Provider: "opentofu", Resources: 5, CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}))

	mgr := NewWithState(sm)
	state, err := mgr.Status("test")
	require.NoError(t, err)
	assert.Equal(t, "test", state.Name)
	assert.Equal(t, "opentofu", state.Provider)
}

func TestStatus_NotFound(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	_, err := mgr.Status("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestStatusAll_Empty(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	mgr := NewWithState(sm)

	states, err := mgr.StatusAll()
	require.NoError(t, err)
	assert.Empty(t, states)
}

func TestStatusAll_Multiple(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	sm := NewStateManagerWithPath(statePath)
	require.NoError(t, sm.Add(ProjectState{Name: "p1", Dir: "/tmp/p1", State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T00:00:00Z", UpdatedAt: "2026-03-21T00:00:00Z"}))
	require.NoError(t, sm.Add(ProjectState{Name: "p2", Dir: "/tmp/p2", State: "applied", Provider: "opentofu", CreatedAt: "2026-03-21T01:00:00Z", UpdatedAt: "2026-03-21T01:00:00Z"}))

	mgr := NewWithState(sm)
	states, err := mgr.StatusAll()
	require.NoError(t, err)
	assert.Len(t, states, 2)
}

func TestWriteTfvars(t *testing.T) {
	mgr := &manager{}
	dir := t.TempDir()

	vars := map[string]any{
		"region":        "us-east-1",
		"instance_type": "t3.micro",
		"count":         2,
	}

	err := mgr.writeTfvars(dir, vars)
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, "raise.auto.tfvars.json"))
	require.NoError(t, err)
	assert.Contains(t, string(data), "us-east-1")
	assert.Contains(t, string(data), "t3.micro")
}

func TestCountResources_Empty(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "")

	mgr := &manager{}
	count := mgr.countResources(t.TempDir())
	assert.Equal(t, 0, count)
}

func TestCountResources_Multiple(t *testing.T) {
	origExecCommand := ExecCommand
	defer func() { ExecCommand = origExecCommand }()
	ExecCommand = fakeExecCommand(0, "aws_instance.web\naws_security_group.allow_http\naws_vpc.main\n")

	mgr := &manager{}
	count := mgr.countResources(t.TempDir())
	assert.Equal(t, 3, count)
}
