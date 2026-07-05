package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/AmadlaOrg/raise-opentofu/opentofu"
	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

const (
	appName = "raise-opentofu"
	version = "1.0.0"
)

var rootCmd = &cobra.Command{
	Use:     appName,
	Short:   "Raise plugin for managing infrastructure via OpenTofu",
	Version: version,
}

var (
	infoOutputFlag string
	infoHeryFlag   bool

	infoCmd = &cobra.Command{
		Use:   "info",
		Short: "Show plugin metadata",
		Run: func(cmd *cobra.Command, args []string) {
			metadata := map[string]any{
				"name":    appName,
				"version": version,
				"engine":  "opentofu",
				"supports": []string{
					"amadla.org/entity/infrastructure@^v1.0.0",
					"amadla.org/entity/infrastructure/cloud@^v1.0.0",
				},
				"description": "Manages infrastructure declaratively via OpenTofu (tofu CLI)",
			}
			if err := writeInfoOutput(os.Stdout, infoOutputFlag, infoHeryFlag, metadata); err != nil {
				fmt.Fprintf(os.Stderr, "Error encoding metadata: %v\n", err)
				os.Exit(1)
			}
		},
	}
)

var (
	upDir         string
	upFilePath    string
	upVars        []string
	upAutoApprove bool

	upCmd = &cobra.Command{
		Use:   "up [name]",
		Short: "Initialize and apply OpenTofu configuration",
		Long:  "Runs tofu init + tofu apply on the specified directory. Optionally reads entity input to generate tfvars.",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runUp,
	}
)

var (
	destroyDir  string
	destroyVars []string

	destroyCmd = &cobra.Command{
		Use:   "destroy [name]",
		Short: "Destroy OpenTofu-managed infrastructure",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runDestroy,
	}
)

var haltCmd = &cobra.Command{
	Use:   "halt [name]",
	Short: "Not applicable for OpenTofu (use destroy instead)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		fmt.Fprintln(os.Stderr, "halt is not applicable for OpenTofu-managed infrastructure.")
		fmt.Fprintln(os.Stderr, "Use 'raise destroy --from opentofu' to tear down infrastructure.")
		return nil
	},
}

var (
	sshUser    string
	sshPort    int
	sshKeyFile string
	sshOutput  string

	sshCmd = &cobra.Command{
		Use:   "ssh <name>",
		Short: "SSH into an OpenTofu-provisioned instance",
		Long:  "Reads the IP from tofu output (--output flag) and opens SSH.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr := opentofu.New()
			if err := mgr.SSH(args[0], sshUser, sshPort, sshKeyFile, sshOutput); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			return nil
		},
	}
)

var (
	statusDir string

	statusCmd = &cobra.Command{
		Use:   "status [name]",
		Short: "Show OpenTofu infrastructure status",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			mgr := opentofu.New()

			if len(args) == 1 {
				state, err := mgr.Status(args[0])
				if err != nil {
					fmt.Fprintf(os.Stderr, "Error: %v\n", err)
					os.Exit(1)
				}
				return opentofu.OutputJSON(state)
			}

			states, err := mgr.StatusAll()
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			return opentofu.OutputJSON(states)
		},
	}
)

var (
	planDir  string
	planVars []string

	planCmd = &cobra.Command{
		Use:   "plan [name]",
		Short: "Preview infrastructure changes",
		Args:  cobra.MaximumNArgs(1),
		RunE:  runPlan,
	}
)

func init() {
	upCmd.Flags().StringVar(&upDir, "dir", "", "Directory containing .tf files")
	upCmd.Flags().StringVarP(&upFilePath, "file", "f", "", "Entity input file for tfvars (JSON or YAML)")
	upCmd.Flags().StringSliceVar(&upVars, "var", nil, "OpenTofu variables (key=value)")
	upCmd.Flags().BoolVar(&upAutoApprove, "auto-approve", true, "Skip interactive approval")

	destroyCmd.Flags().StringVar(&destroyDir, "dir", "", "Directory containing .tf files")
	destroyCmd.Flags().StringSliceVar(&destroyVars, "var", nil, "OpenTofu variables (key=value)")

	sshCmd.Flags().StringVarP(&sshUser, "user", "u", "", "SSH user")
	sshCmd.Flags().IntVarP(&sshPort, "port", "p", 22, "SSH port")
	sshCmd.Flags().StringVarP(&sshKeyFile, "key", "k", "", "SSH private key file")
	sshCmd.Flags().StringVar(&sshOutput, "output", "public_ip", "OpenTofu output name containing the IP address")

	statusCmd.Flags().StringVar(&statusDir, "dir", "", "Directory containing .tf files")

	planCmd.Flags().StringVar(&planDir, "dir", "", "Directory containing .tf files")
	planCmd.Flags().StringSliceVar(&planVars, "var", nil, "OpenTofu variables (key=value)")

	infoCmd.Flags().StringVarP(&infoOutputFlag, "output", "o", "table", "Output format: table, json, yaml")
	infoCmd.Flags().BoolVar(&infoHeryFlag, "hery", false, "Wrap output in HERY envelope (_type, _body)")

	rootCmd.AddCommand(infoCmd)
	rootCmd.AddCommand(upCmd)
	rootCmd.AddCommand(haltCmd)
	rootCmd.AddCommand(destroyCmd)
	rootCmd.AddCommand(sshCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(planCmd)
}

func writeInfoOutput(w io.Writer, format string, hery bool, data map[string]any) error {
	if hery {
		return writeHeryOutput(w, format, data)
	}

	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(data)
	case "yaml":
		bytes, err := yaml.Marshal(data)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(w, string(bytes))
		return err
	default:
		table := tablewriter.NewWriter(w)
		table.Header("Field", "Value")
		table.Append("Name", fmt.Sprint(data["name"]))
		table.Append("Version", fmt.Sprint(data["version"]))
		table.Append("Engine", fmt.Sprint(data["engine"]))
		table.Append("Description", fmt.Sprint(data["description"]))
		if supports, ok := data["supports"].([]string); ok {
			table.Append("Supports", strings.Join(supports, "\n"))
		}
		table.Render()
		return nil
	}
}

type heryEnvelope struct {
	Type string `json:"_type" yaml:"_type"`
	Body any    `json:"_body" yaml:"_body"`
}

func writeHeryOutput(w io.Writer, format string, data map[string]any) error {
	envelope := heryEnvelope{
		Type: "amadla.org/entity/tools/info@v1.0.0",
		Body: data,
	}

	switch format {
	case "json":
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(envelope)
	case "table":
		fmt.Fprintf(w, "_type: %s\n\n", envelope.Type)
		table := tablewriter.NewWriter(w)
		table.Header("Field", "Value")
		table.Append("Name", fmt.Sprint(data["name"]))
		table.Append("Version", fmt.Sprint(data["version"]))
		table.Append("Engine", fmt.Sprint(data["engine"]))
		table.Append("Description", fmt.Sprint(data["description"]))
		if supports, ok := data["supports"].([]string); ok {
			table.Append("Supports", strings.Join(supports, "\n"))
		}
		table.Render()
		return nil
	default:
		bytes, err := yaml.Marshal(envelope)
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(w, string(bytes))
		return err
	}
}

// entityInput represents the infrastructure entity format.
type entityInput struct {
	Type    string      `json:"_type" yaml:"_type"`
	Extends string      `json:"_extends" yaml:"_extends"`
	Meta    any         `json:"_meta" yaml:"_meta"`
	Body    *entityBody `json:"_body" yaml:"_body"`
}

type entityBody struct {
	Dir       string         `json:"dir" yaml:"dir"`
	Variables map[string]any `json:"variables" yaml:"variables"`
	SSH       *entitySSH     `json:"ssh" yaml:"ssh"`
	IPOutput  string         `json:"ip_output" yaml:"ip_output"`
}

type entitySSH struct {
	User       string `json:"user" yaml:"user"`
	Port       int    `json:"port" yaml:"port"`
	PrivateKey string `json:"private_key" yaml:"private_key"`
}

func runUp(cmd *cobra.Command, args []string) error {
	dir := upDir
	var vars map[string]any

	// Parse entity input if provided
	if upFilePath != "" {
		entityDir, entityVars, err := parseEntityInput(upFilePath)
		if err != nil {
			return err
		}
		if entityDir != "" && dir == "" {
			dir = entityDir
		}
		vars = entityVars
	}

	if dir == "" {
		dir = "."
	}

	name := ""
	if len(args) == 1 {
		name = args[0]
	}

	mgr := opentofu.New()
	config := &opentofu.ProjectConfig{
		Name:        name,
		Dir:         dir,
		Variables:   vars,
		VarFlags:    upVars,
		AutoApprove: upAutoApprove,
	}

	state, err := mgr.Up(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	return opentofu.OutputJSON(state)
}

func runDestroy(cmd *cobra.Command, args []string) error {
	name := ""
	if len(args) == 1 {
		name = args[0]
	}

	mgr := opentofu.New()

	dir := destroyDir
	if dir == "" && name != "" {
		// Try to get dir from stored state
		stored, err := mgr.Status(name)
		if err == nil {
			dir = stored.Dir
		}
	}
	if dir == "" {
		dir = "."
	}

	if err := mgr.Destroy(name, dir, destroyVars); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "Infrastructure destroyed\n")
	return nil
}

func runPlan(cmd *cobra.Command, args []string) error {
	dir := planDir
	if dir == "" {
		dir = "."
	}

	mgr := opentofu.New()
	if err := mgr.Plan(dir, planVars); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	return nil
}

func parseEntityInput(filePath string) (string, map[string]any, error) {
	var input io.Reader

	if filePath == "-" {
		input = os.Stdin
	} else {
		f, err := os.Open(filePath)
		if err != nil {
			return "", nil, fmt.Errorf("cannot open file: %w", err)
		}
		defer f.Close()
		input = f
	}

	data, err := io.ReadAll(input)
	if err != nil {
		return "", nil, fmt.Errorf("cannot read input: %w", err)
	}

	var entity entityInput
	if err := json.Unmarshal(data, &entity); err != nil {
		if err := yaml.Unmarshal(data, &entity); err != nil {
			return "", nil, fmt.Errorf("input is neither valid JSON nor YAML: %w", err)
		}
	}

	if entity.Body == nil {
		return "", nil, fmt.Errorf("input missing _body field")
	}

	return entity.Body.Dir, entity.Body.Variables, nil
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(2)
	}
}
