# Security Policy

## Supported Versions

Before the first stable release, security fixes are applied to the `main` branch. After releases begin, only the latest release line will receive security fixes unless otherwise announced.

## Reporting a Vulnerability

Please use GitHub's private vulnerability reporting feature for this repository. Do not open a public issue containing exploitable details.

Include: the affected version or commit, reproduction conditions, expected impact, and any suggested mitigation. Do not include real credentials, account data, private IP inventories, or personal information.

## Security Boundaries

Media Exporter does not store provider accounts, cookies, API keys, or media content. It makes limited requests to public service endpoints and exports summarized states through Prometheus metrics.

The default installation allows only loopback access. If Prometheus runs on another host, allowlist only that host or its trusted network. Public access should be protected by an external firewall and is not recommended by default.
