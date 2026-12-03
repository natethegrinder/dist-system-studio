# DistSys Studio (`dist-system-studio`)

A **100% local-first, Pluralsight-inspired interactive learning studio** tailored to **MIT 6.5840 / 6.824 (*Distributed Systems*)** and its modern production counterparts across **Kubernetes (`etcd`)**, **LLM Inference Engines (`vLLM` & `SGLang`)**, **Apache Spark**, and **Cloud Object Storage (`AWS S3` & `Azure Storage`)**.

---

## Quick Start (Single-Command Local Startup)

### Prerequisites
- **Go `1.22+`** (with `clang`/`gcc` for `go test -race`)
- **Node.js `18+`** & `npm`

### 1. Install Dependencies
```bash
make setup
```

### 2. Launch Full Local Studio (`localhost:3000` + `localhost:8080`)
```bash
make dev
```
Open **`http://localhost:3000`** in your browser. Pressing `Ctrl+C` cleanly shuts down both the Go Execution Daemon and Next.js server.

---

## Local Hybrid Architecture

```text
dist-system-studio/
├── web/                        # Next.js (App Router, TypeScript, Tailwind CSS)
│   ├── src/app/                # Pluralsight Course Dashboard & 4-Tab Player
│   ├── src/components/
│   │   ├── simulators/         # Raft Cluster + Lamport Sim, Shard Ring + RDMA P/D Sim, Trace Viewer
│   │   ├── player/             # TOC Sidebar, Offline Monaco IDE + DiffEditor, Notes, Skill Checks
│   │   └── mdx/                # next-mdx-remote renderer with custom protocol callouts
├── daemon/                     # Local Go HTTP + WebSocket Execution Server (:8080)
│   ├── cmd/server/             # Daemon entrypoint with graceful shutdown
│   ├── internal/db/            # SQLite WAL persistence (daemon/data/studio.db)
│   ├── internal/workspace/     # Isolated student workspaces vs. immutable curriculum
│   ├── internal/runner/        # Process-group sandboxed `go test -v -race` + fault env flags
│   └── internal/tracer/        # Real-time TRACE_EVENT:{...} JSON stream parser
└── curriculum/                 # 5-Phase MDX Course + Shared `simnet` + 8 Go Mini-Labs
    ├── manifest.json           # Full Phase -> Module -> Lesson + Phase Summary tree
    ├── pkg/simnet/             # Unreliable gob-isolated RPC simulator + TRACE_EVENT emitter
    ├── phase-01-foundations/   # MapReduce (Lab 1.1), At-Most-Once KV (Lab 1.2), GFS, Summary
    ├── phase-02-consensus/     # Raft Election (Lab 2.1), Replication (Lab 2.2), Snapshots, ZK, Summary
    ├── phase-03-sharding-tx/   # Shard Controller (Lab 3.1), Live Migration (Lab 3.2), Spanner, FaRM, Summary
    ├── phase-04-caching-consistency/ # Linearizability, Memcached Leases (Lab 4.1), Prefix Router (Lab 4.2), Summary
    └── phase-05-capstone/      # 3 Production Capstone Blueprints + Chaos Engineering Rubric
```

---

## Key Capabilities

1. **Pluralsight-Style 4-Tab Course Player**:
   - **Concept & Readings**: MIT paper distillations, core protocol invariants, failure diagrams, and persisted **Skill Check** quizzes.
   - **Interactive Visualizer**: Deterministic virtual-clock simulators (**Raft Cluster & Lamport Space-Time Simulator**, **Consistent Hashing & Live Shard Migration / RDMA P-D Simulator**, and **Phase Scenario Simulators**) with `Play/Pause`, `Step Forward`, `Step Back`, `Kill/Restart Node`, `Toggle Partition`, and `Drop Next RPC`.
   - **Mini-Lab Playground**: Offline-bundled Monaco Go Editor, side-by-side **Reference Solution Diff** (`DiffEditor`), SQLite checkpoints, fault-injection controls (`Run with -race`, `Inject 20% Packet Loss`, `Delay ms`), streaming terminal output, and one-click toggle to **Visual Execution Trace** (rendering your Go code's live `TRACE_EVENT` stream onto a Lamport Space-Time diagram).
   - **Real-World Practice Bridge**: Concrete production mappings across **Kubernetes (`etcd`, `resourceVersion`, Controller Leases)**, **LLM Inference (`vLLM` PagedAttention/APC, `SGLang` RadixAttention, Mooncake/NIXL RDMA P/D Disaggregation)**, and **Cloud Storage/Compute (`Spark`, `S3`, `Azure Storage`)**.

3. **Readings, Notes & AI Mode**:
   - Every lesson lists clickable source links (MIT paper/lab/lecture notes and production references) from `lesson.json` `readings`, also appended to the MDX as *Official Readings & Paper Links*.
   - **Notes** is a MarkText-style editor: type directly in rendered mode (`#`, `**bold**`, `` `code` ``, fences, `- [ ]` tasks, `/` block menu), or switch to Split / raw `.md`. Autosaves to SQLite.
   - **AI Mode** offers your locally configured `agy` or `codex` CLI. Each saved session belongs to one agent and resumes that agent's conversation; lesson context is optional per prompt, and answers can be appended to Notes. Codex uses read-only filesystem access. Set `AGY_BIN` or `CODEX_BIN` if the executable is not on `PATH`. See `docs/architecture/decisions/0001-agy-headless-bridge.md` and `0002-codex-agent.md`.

2. **Automated Verification Suite**:
```bash
make test
```
Runs `go test -race` across `/daemon`, `curriculum/pkg/simnet`, and all 8 reference mini-lab solutions, followed by strict TypeScript (`tsc --noEmit`) and production Next.js compilation (`next build`).
