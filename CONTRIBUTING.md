# Contributing to p2p

Thank you for your interest in improving `p2p`. This document outlines the standards, philosophy, and contribution guidelines for the project.

---

## 1. AI Usage Policy

We maintain a strict and uncompromising stance regarding automated code generation and AI assistance:

### No AI Code Slop
- **Do NOT submit unvetted, blindly generated code dumps** produced by Large Language Models or AI tools.
- Hallucinated APIs, unnecessary abstractions, redundant boilerplate, and unverified logic will be rejected immediately.

### Mandatory Disclosure
- If an AI tool was used to assist in writing, structuring, or drafting any portion of your submission, **you must explicitly disclose this** in your Pull Request description.

### Total Author Accountability
- As the committer, **you are 100% responsible for every single line of code you submit**.
- You must thoroughly understand how the code works, why specific choices were made, its memory allocations, and its concurrency safety.
- You must be able to explain, defend, and debug any part of your submission during review. If you cannot explain why a line exists without asking an AI, do not submit it.

### Permitted & Encouraged AI Use
- AI tools are welcome and encouraged for:
  - Adversarial code review and sanity checking.
  - Discovering security flaws, edge cases, and protocol weaknesses.
  - Identifying concurrency race conditions.
  - Generating ideas for test cases and failure scenarios.

---

## 2. Reporting Security Vulnerabilities

`p2p` establishes direct network tunnels across NAT boundaries and leverages the public BitTorrent DHT for decentralized signaling. Vulnerability hunting and security audits are warmly welcomed and strongly encouraged.

When reporting a security issue or vulnerability (e.g., denial of service, memory exhaustion, packet injection, encryption bypass, or DHT manipulation):

### Required Breakdown
Every security report or issue **must** include a comprehensive, step-by-step reproduction breakdown:

1. **Environment Details**: Operating system(s), Go version, network topology (symmetric NAT, cone NAT, direct IP, etc.).
2. **Step-by-Step Reproduction**: Exact CLI commands, configuration options, or UI interactions needed to trigger the flaw.
3. **Proof-of-Concept (PoC)**: Minimal reproduction script, test payload, or packet capture (`.pcap`) demonstrating the problem.
4. **Observed vs. Expected Behavior**: What actually happened (e.g., crash, unauthenticated connection, leaked payload) versus what should have happened.
5. **Impact Analysis**: Threat assessment (local privilege escalation, remote code execution, DoS, traffic interception).
6. **Suggested Remediation**: If you have identified a fix or mitigation, describe it or include a proposed patch.

---

## 3. Engineering & Code Standards

### CGO is required for the GUI, keep it isolated
- The GUI (`internal/gui`) is built with Fyne, which needs CGO and system OpenGL/X11/Wayland libraries. This is an accepted tradeoff for a native (non-webview) desktop UI — don't try to work around it with build tags that fork behavior between CGO/non-CGO builds.
- Everything outside `internal/gui` (`internal/cli`, `internal/facade`, `internal/tunnel`, `internal/signaling`, `internal/nat`, `internal/protocol`) should stay free of CGO and platform-specific dependencies, so the headless path stays easy to reason about and test.
- Avoid kernel-level drivers or proprietary libraries anywhere in the codebase.

### Concurrency & Performance
- Always use `sync.Pool` for high-frequency byte allocations on the packet streaming hot path.
- Respect goroutine lifecycles: every spawned goroutine must have a deterministic exit path triggered by `context.Context` cancellation or channel closing.
- Verify zero goroutine leaks before submitting PRs.

### Testing & Verification
- All tests must pass with the Go race detector enabled:
  ```bash
  go test -v -race -count=1 ./...
  ```
- Any new features, protocol adjustments, or bug fixes must include accompanying automated tests (unit tests in `internal/` or end-to-end tests in `test/e2e/`).

### Code Style & Static Analysis
- Run the same checks enforced by CI:
  ```bash
  gofmt -s -w .
  go vet ./...
  golangci-lint run --config=.golangci.yml ./...
  deadcode ./...
  govulncheck ./...
  ```
- Do not ignore errors (`_ = ...`), panic needlessly, or leave `recover()` guards in production code.
- Keep variable names idiomatic, concise, and intentional. Avoid sprawling helper functions for simple tasks.

---

## 4. Pull Request Process

1. Fork the repository and create your feature/fix branch from `main`:
   ```bash
   git checkout -b feat/my-improvement
   ```
2. Write clean, focused commits with imperative commit messages (e.g., `dht: handle edge case in compact sdp parser`).
3. Ensure all tests pass with `-race`.
4. Open a Pull Request against `main`. In your description:
   - State the problem your PR solves.
   - Summarize the architectural or logic changes.
   - Include test results and reproduction steps.
   - Include the AI disclosure statement (confirming whether AI tools were used, and if so, how).
