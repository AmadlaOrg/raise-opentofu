package opentofu

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var ExecCommand = exec.Command

// ProjectConfig holds the configuration for an OpenTofu project.
type ProjectConfig struct {
	Name        string         `json:"name"`
	Dir         string         `json:"dir"`
	Variables   map[string]any `json:"variables,omitempty"`
	VarFlags    []string       `json:"var_flags,omitempty"`
	AutoApprove bool           `json:"auto_approve"`
}

// ProjectState represents the state of a managed OpenTofu project.
type ProjectState struct {
	Name      string         `json:"name"`
	Dir       string         `json:"dir"`
	State     string         `json:"state"`
	Provider  string         `json:"provider"`
	Resources int            `json:"resources"`
	Outputs   map[string]any `json:"outputs,omitempty"`
	CreatedAt string         `json:"created_at"`
	UpdatedAt string         `json:"updated_at"`
}

// Manager defines the interface for managing OpenTofu projects.
type Manager interface {
	Up(config *ProjectConfig) (*ProjectState, error)
	Destroy(name string, dir string, vars []string) error
	Plan(dir string, vars []string) error
	SSH(name string, user string, port int, keyFile string, outputName string) error
	Status(name string) (*ProjectState, error)
	StatusAll() ([]ProjectState, error)
}

type manager struct {
	stateManager StateManager
}

// New creates a new OpenTofu manager.
func New() Manager {
	return &manager{
		stateManager: NewStateManager(),
	}
}

// NewWithState creates a new OpenTofu manager with a custom state manager (for testing).
func NewWithState(sm StateManager) Manager {
	return &manager{
		stateManager: sm,
	}
}

// Up initializes and applies OpenTofu configuration.
func (m *manager) Up(config *ProjectConfig) (*ProjectState, error) {
	dir := config.Dir
	if dir == "" {
		return nil, fmt.Errorf("directory is required")
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve directory: %w", err)
	}

	// Derive name from directory if not provided
	name := config.Name
	if name == "" {
		name = filepath.Base(absDir)
	}

	// Write tfvars.json if variables provided
	if len(config.Variables) > 0 {
		if err := m.writeTfvars(absDir, config.Variables); err != nil {
			return nil, fmt.Errorf("failed to write tfvars: %w", err)
		}
	}

	// Step 1: tofu init
	initArgs := []string{"-chdir=" + absDir, "init", "-input=false"}
	cmd := ExecCommand("tofu", initArgs...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("tofu init failed: %s: %w", strings.TrimSpace(string(output)), err)
	}

	// Step 2: tofu apply
	applyArgs := []string{"-chdir=" + absDir, "apply", "-input=false"}
	if config.AutoApprove {
		applyArgs = append(applyArgs, "-auto-approve")
	}
	for _, v := range config.VarFlags {
		applyArgs = append(applyArgs, "-var", v)
	}

	cmd = ExecCommand("tofu", applyArgs...)
	output, err = cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("tofu apply failed: %s: %w", strings.TrimSpace(string(output)), err)
	}

	// Get resource count and outputs
	resources := m.countResources(absDir)
	outputs := m.getOutputs(absDir)

	now := time.Now().UTC().Format(time.RFC3339)
	state := &ProjectState{
		Name:      name,
		Dir:       absDir,
		State:     "applied",
		Provider:  "opentofu",
		Resources: resources,
		Outputs:   outputs,
		CreatedAt: now,
		UpdatedAt: now,
	}

	// Check if already exists in our state, update if so
	existing, err := m.stateManager.Get(name)
	if err == nil {
		state.CreatedAt = existing.CreatedAt
		if err := m.stateManager.Remove(name); err != nil {
			return nil, fmt.Errorf("failed to update state: %w", err)
		}
	}

	if err := m.stateManager.Add(*state); err != nil {
		return nil, fmt.Errorf("applied but failed to save state: %w", err)
	}

	return state, nil
}

// Destroy tears down OpenTofu-managed infrastructure.
func (m *manager) Destroy(name string, dir string, vars []string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("failed to resolve directory: %w", err)
	}

	args := []string{"-chdir=" + absDir, "destroy", "-auto-approve", "-input=false"}
	for _, v := range vars {
		args = append(args, "-var", v)
	}

	cmd := ExecCommand("tofu", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("tofu destroy failed: %s: %w", strings.TrimSpace(string(output)), err)
	}

	// Remove from our state
	if name != "" {
		_ = m.stateManager.Remove(name)
	} else {
		// Try to find by dir
		states, _ := m.stateManager.LoadAll()
		for _, s := range states {
			if s.Dir == absDir {
				_ = m.stateManager.Remove(s.Name)
				break
			}
		}
	}

	return nil
}

// Plan runs tofu plan to preview changes.
func (m *manager) Plan(dir string, vars []string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("failed to resolve directory: %w", err)
	}

	// Ensure initialized
	initArgs := []string{"-chdir=" + absDir, "init", "-input=false"}
	cmd := ExecCommand("tofu", initArgs...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("tofu init failed: %s: %w", strings.TrimSpace(string(output)), err)
	}

	args := []string{"-chdir=" + absDir, "plan", "-input=false"}
	for _, v := range vars {
		args = append(args, "-var", v)
	}

	cmd = ExecCommand("tofu", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tofu plan failed: %w", err)
	}

	return nil
}

// SSH connects to an instance using an IP from tofu output.
func (m *manager) SSH(name string, user string, port int, keyFile string, outputName string) error {
	stored, err := m.stateManager.Get(name)
	if err != nil {
		return fmt.Errorf("project %q not found in state: %w", name, err)
	}

	if outputName == "" {
		outputName = "public_ip"
	}

	// Get IP from tofu output
	ip, err := m.getOutputValue(stored.Dir, outputName)
	if err != nil {
		return fmt.Errorf("failed to get IP from output %q: %w", outputName, err)
	}

	if ip == "" {
		return fmt.Errorf("output %q is empty — no IP address available", outputName)
	}

	if user == "" {
		user = "root"
	}
	if port <= 0 {
		port = 22
	}

	sshArgs := []string{
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=" + os.DevNull,
		"-p", fmt.Sprintf("%d", port),
	}
	if keyFile != "" {
		sshArgs = append(sshArgs, "-i", keyFile)
	}
	sshArgs = append(sshArgs, fmt.Sprintf("%s@%s", user, ip))

	cmd := ExecCommand("ssh", sshArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// Status returns the current state of a managed project.
func (m *manager) Status(name string) (*ProjectState, error) {
	stored, err := m.stateManager.Get(name)
	if err != nil {
		return nil, fmt.Errorf("project %q not found in state: %w", name, err)
	}

	// Refresh resource count and outputs from live state
	stored.Resources = m.countResources(stored.Dir)
	stored.Outputs = m.getOutputs(stored.Dir)

	if stored.Resources > 0 {
		stored.State = "applied"
	} else {
		stored.State = "empty"
	}

	_ = m.stateManager.UpdateState(name, stored.State)

	return stored, nil
}

// StatusAll returns all managed projects.
func (m *manager) StatusAll() ([]ProjectState, error) {
	states, err := m.stateManager.LoadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to load state: %w", err)
	}
	if len(states) == 0 {
		return []ProjectState{}, nil
	}
	return states, nil
}

// writeTfvars writes variables to a .auto.tfvars.json file.
func (m *manager) writeTfvars(dir string, vars map[string]any) error {
	data, err := json.MarshalIndent(vars, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal variables: %w", err)
	}

	path := filepath.Join(dir, "raise.auto.tfvars.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("failed to write tfvars file: %w", err)
	}

	return nil
}

// countResources counts the resources in the current state.
func (m *manager) countResources(dir string) int {
	cmd := ExecCommand("tofu", "-chdir="+dir, "state", "list")
	output, err := cmd.Output()
	if err != nil {
		return 0
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	count := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

// getOutputs returns all outputs as a map.
func (m *manager) getOutputs(dir string) map[string]any {
	cmd := ExecCommand("tofu", "-chdir="+dir, "output", "-json")
	output, err := cmd.Output()
	if err != nil {
		return nil
	}

	var raw map[string]struct {
		Value any `json:"value"`
		Type  any `json:"type"`
	}
	if err := json.Unmarshal(output, &raw); err != nil {
		return nil
	}

	result := make(map[string]any)
	for k, v := range raw {
		result[k] = v.Value
	}
	return result
}

// getOutputValue returns a single output value as a string.
func (m *manager) getOutputValue(dir string, name string) (string, error) {
	cmd := ExecCommand("tofu", "-chdir="+dir, "output", "-raw", name)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("tofu output failed: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

// OutputJSON writes a value as indented JSON to stdout.
func OutputJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
