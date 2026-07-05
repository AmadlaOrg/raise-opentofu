# raise-opentofu

Raise plugin for managing infrastructure declaratively via OpenTofu (tofu CLI).

Unlike other raise plugins that manage individual VMs/instances imperatively, raise-opentofu wraps OpenTofu's declarative workflow: weaver generates `.tf` files from templates, then raise-opentofu executes `tofu init` + `tofu apply`.

## Prerequisites

- OpenTofu (`tofu`) installed (https://opentofu.org/)
- Provider credentials configured (e.g. AWS credentials, GCP service account)

## Usage

```bash
# Apply infrastructure from .tf files
raise up --provider opentofu --dir ./infra myproject

# With entity input (generates .auto.tfvars.json)
raise up --provider opentofu -f infra.yaml --dir ./infra myproject

# Preview changes
raise-opentofu plan --dir ./infra

# Show status
raise status --provider opentofu myproject

# SSH (reads IP from tofu output)
raise ssh --provider opentofu myproject --output public_ip -u ubuntu

# Destroy
raise destroy --provider opentofu myproject --dir ./infra
```

## Entity Format

```yaml
_type: amadla.org/entity/infrastructure/cloud@v1.0.0
_body:
  dir: ./infra
  variables:
    region: us-east-1
    instance_type: t3.micro
    ami: ami-0abcdef1234567890
  ssh:
    user: ubuntu
    private_key: ~/.ssh/id_rsa
  ip_output: public_ip
```

## How It Works

1. Entity `variables` are written to `raise.auto.tfvars.json`
2. `tofu init` initializes the working directory
3. `tofu apply -auto-approve` creates/updates infrastructure
4. Resource count and outputs are tracked in raise state
5. `tofu destroy` tears down infrastructure

## State Management

raise-opentofu tracks which projects are managed (name, dir, resource count) in `~/.local/share/raise/opentofu/state.json`. The actual infrastructure state lives in OpenTofu's own `.tfstate` files.

## License

MIT
