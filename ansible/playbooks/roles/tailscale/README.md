# tailscale

Installs Tailscale and runs the node as a subnet router, so devices on the
tailnet can reach the home LAN (e.g. `10.0.0.0/16`) from anywhere without a
public IP or port forwarding.

## Usage

1. Create an auth key: https://login.tailscale.com/admin/settings/keys
   (reusable if you have more than one router; pre-approved is handy).
2. Store it in the vault as `vault_tailscale_authkey`:

       ansible-vault edit inventory/group_vars/all/vault.yml

3. Run:

       ansible-playbook playbooks/tailscale.yaml

4. Routes are approved automatically if the tailnet policy contains
   `files/policy-snippet.hujson` (tagOwners + autoApprovers for
   `tag:subnet-router`) and the auth key may apply that tag. Otherwise approve
   them in the admin console (Machines -> node -> Edit route settings).
5. On clients, install Tailscale and log in (Linux: `tailscale up --accept-routes`).

## Split DNS

Domains in `tailscale_split_dns` are resolved by the given nameservers for every
device on the tailnet (e.g. `*.satriashp.site` via Pi-hole). The role reads the
current settings from the Tailscale API once per run, from the control machine,
and only sends domains whose nameservers differ. Domains not listed are left alone.

Needs an API key (Settings -> Keys -> Generate API key) stored as
`vault_tailscale_api_key`. API keys expire (max 90 days).

## Variables

| Variable | Default | Notes |
|---|---|---|
| `tailscale_authkey` | `vault_tailscale_authkey` | Only needed for the first login |
| `tailscale_hostname` | `inventory_hostname` | |
| `tailscale_advertise_routes` | node's LAN subnet | Set to `10.0.0.0/16` in group_vars |
| `tailscale_accept_dns` | `false` | Keeps consul/dnsmasq `resolv.conf` intact |
| `tailscale_advertise_tags` | `[]` | `tag:subnet-router` in group_vars. If a logged-in node's tags differ, it re-authenticates with the auth key |
| `tailscale_ssh` | `false` | |
| `tailscale_split_dns` | `{}` | e.g. `{satriashp.site: [10.0.0.2]}`. Set through the Tailscale API |
| `tailscale_api_key` | `vault_tailscale_api_key` | Only needed when `tailscale_split_dns` is set |
| `tailscale_tailnet` | `-` | `-` = the API key's tailnet |

Add more hosts to `tailscale_subnet_routers` for failover; Tailscale picks
one primary router per route.
