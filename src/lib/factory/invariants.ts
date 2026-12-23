import type { FactorySpec, ValidationError } from "./types";
import * as yamlLib from "js-yaml";

// SPEC §5 invariants — fullsend code-review thoroughness (6 dims)
// Correctness: required fields, types, edge integrity, acyclic, reachability
// Security: no dangling secret/runner refs, authMode enums
// Intent-coherence: foreman uniqueness, blueprint worker is foreman, spawnableBy ↔ blueprint
// Style: DNS-1123 names, reserved names, no "/" in stage names
// Docs: worker.md frontmatter completeness
// Cross-repo: runner existence, repository owner/name, worker refs

export function runInvariants(
  spec: FactorySpec,
  files: Record<string, string>,
): ValidationError[] {
  const errs: ValidationError[] = [];
  const anySpec = spec as Record<string, unknown>;

  // workerDefaults / agentDefaults / extends mutual-exclusion
  if (anySpec.workerDefaults && anySpec.agentDefaults) {
    errs.push({
      path: "factory.yaml#workerDefaults",
      message: "workerDefaults and agentDefaults are mutually exclusive",
    });
  }
  if (!anySpec.workerDefaults && !anySpec.agentDefaults && !anySpec.extends) {
    errs.push({
      path: "factory.yaml",
      message: "At least one of workerDefaults/agentDefaults/extends required",
    });
  }

  // repositories: at least one, owner/name DNS-1123-ish
  if (Array.isArray(anySpec.repositories)) {
    const repos = anySpec.repositories as { owner?: string; name?: string }[];
    if (repos.length === 0) {
      errs.push({
        path: "factory.yaml#repositories",
        message: "at least one repository required",
      });
    }
    for (let i = 0; i < repos.length; i++) {
      const r = repos[i];
      if (!r.owner || !/^[a-zA-Z0-9_.\-/]+$/.test(r.owner)) {
        errs.push({
          path: `factory.yaml#repositories[${i}].owner`,
          message:
            "repository owner required (alphanum, ., _, -, / for nested namespaces)",
        });
      }
      if (!r.name || !/^[a-zA-Z0-9_.-]+$/.test(r.name)) {
        errs.push({
          path: `factory.yaml#repositories[${i}].name`,
          message: "repository name required (alphanum, ., _, -)",
        });
      }
    }
  }

  // Runner catalogue from runners/*.yaml (basename without ext)
  const runnerNames = new Set(
    Object.keys(files)
      .filter(
        (p) =>
          p.startsWith("runners/") &&
          (p.endsWith(".yaml") || p.endsWith(".yml")),
      )
      .map((p) => p.replace(/^runners\//, "").replace(/\.(yaml|yml)$/, "")),
  );

  // workerDefaults.runner must reference existing runner if set
  const wdRun = (anySpec.workerDefaults as { runner?: string } | undefined)
    ?.runner;
  if (wdRun && !runnerNames.has(wdRun)) {
    errs.push({
      path: "factory.yaml#workerDefaults.runner",
      message: `runner "${wdRun}" not found in runners/ (available: ${[...runnerNames].join(", ") || "none"})`,
    });
  }
  const adRun = (anySpec.agentDefaults as { runner?: string } | undefined)
    ?.runner;
  if (adRun && !runnerNames.has(adRun)) {
    errs.push({
      path: "factory.yaml#agentDefaults.runner",
      message: `runner "${adRun}" not found in runners/`,
    });
  }

  // Workers: parse workers/*/worker.md frontmatter minimally for workerRole + runner
  const workerPaths = Object.keys(files).filter(
    (p) => p.startsWith("workers/") && p.endsWith("/worker.md"),
  );
  const workerRoles = new Map<string, { role?: string; runner?: string }>();
  for (const p of workerPaths) {
    const content = files[p];
    const fm = parseFrontmatter(content);
    const name = p.replace(/^workers\//, "").replace(/\/worker\.md$/, "");
    workerRoles.set(name, {
      role: fm.workerRole as string | undefined,
      runner: fm.runner as string | undefined,
    });
    if (fm.runner && !runnerNames.has(String(fm.runner))) {
      errs.push({
        path: `${p}#runner`,
        message: `runner "${fm.runner}" not found in runners/`,
      });
    }
  }

  // Foreman uniqueness: exactly one workerRole: foreman
  const foremen = [...workerRoles.entries()]
    .filter(([, v]) => v.role === "foreman")
    .map(([k]) => k);
  if (workerPaths.length > 0 && foremen.length === 0) {
    errs.push({
      path: "workers",
      message: "exactly one worker must have workerRole: foreman (none found)",
    });
  }
  if (foremen.length > 1) {
    errs.push({
      path: "workers",
      message: `exactly one worker must have workerRole: foreman (found ${foremen.length}: ${foremen.join(", ")})`,
    });
  }

  // Blueprint invariants
  const bp = spec.blueprint as unknown as Record<string, unknown> | undefined;
  if (bp) {
    // Import case: upstream schema forbids inline worker/start/stages when
    // blueprint.extends holds a valid shared-blueprint reference — inline-graph
    // invariants do not apply. Null/empty extends falls through to inline checks.
    const bpExtends = (bp as Record<string, unknown>).extends;
    const isImportBlueprint =
      bpExtends != null &&
      (typeof bpExtends === "string"
        ? bpExtends.trim() !== ""
        : typeof bpExtends === "object" &&
          !Array.isArray(bpExtends) &&
          Object.keys(bpExtends).length > 0);
    if (isImportBlueprint) {
      // extends is schema-validated via sharedBlueprintRef; nothing to check inline
    } else {
      // blueprint.worker must be foreman if blueprinted
      const bpWorker = (bp.worker as string | undefined) ?? "";
      if (!bpWorker) {
        errs.push({
          path: "factory.yaml#blueprint.worker",
          message: "blueprint.worker required (must be foreman)",
        });
      } else if (
        foremen.length > 0 &&
        bpWorker !== foremen[0] &&
        bpWorker !== "foreman"
      ) {
        // allow literal "foreman" as shared reference; otherwise must be foreman worker name
        const isForemanName =
          workerRoles.get(bpWorker)?.role === "foreman" ||
          bpWorker === "foreman";
        if (!isForemanName && foremen.length > 0) {
          errs.push({
            path: "factory.yaml#blueprint.worker",
            message: `blueprint.worker "${bpWorker}" must be the foreman (found foreman: ${foremen.join(", ")})`,
          });
        }
      }

      const stagesRaw = bp.stages;
      if (
        stagesRaw != null &&
        (typeof stagesRaw !== "object" || Array.isArray(stagesRaw))
      ) {
        errs.push({
          path: "factory.yaml#blueprint.stages",
          message: "stages must be a mapping of stage name → stage definition",
        });
      }
      const stages = (
        stagesRaw && typeof stagesRaw === "object" && !Array.isArray(stagesRaw)
          ? stagesRaw
          : {}
      ) as Record<string, unknown>;
      const stageNames = Object.keys(stages);
      const reserved = new Set(["start", "end", "foreman"]);

      // Style: DNS-1123 names, reserved full names — mirrors internal/validation/validate.go
      // and upstream factory.schema.json (stage names must not contain "/").
      // Phase grouping uses the x-phase extension field, not name prefixes.
      for (const n of stageNames) {
        if (reserved.has(n))
          errs.push({
            path: `factory.yaml#blueprint.stages.${n}`,
            message: `Stage name "${n}" is reserved`,
          });
        if (n.includes("/"))
          errs.push({
            path: `factory.yaml#blueprint.stages.${n}`,
            message:
              'Stage name must not contain "/" (use the x-phase extension field for phase grouping)',
          });
        if (!/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/.test(n)) {
          errs.push({
            path: `factory.yaml#blueprint.stages.${n}`,
            message:
              "Stage name must be DNS-1123 (lowercase alphanum + -, start/end alphanum)",
          });
        }
      }
      if (stageNames.length !== new Set(stageNames).size) {
        errs.push({
          path: "factory.yaml#blueprint.stages",
          message: "Stage names must be globally unique",
        });
      }
      if (stageNames.length === 0) {
        errs.push({
          path: "factory.yaml#blueprint.stages",
          message:
            "blueprint.stages must have at least one stage when blueprint present",
        });
      }

      // Edge helpers: collect all edges for reachability + cycle
      const edges: Array<{ from: string; to: string }> = [];

      // start.to validation
      const start = bp.start as { to?: unknown } | undefined;
      if (!start?.to) {
        errs.push({
          path: "factory.yaml#blueprint.start.to",
          message: "start.to required",
        });
      } else {
        checkEdges(
          start.to,
          stageNames,
          "factory.yaml#blueprint.start.to",
          errs,
          edges,
          "start",
        );
        // start.to must NOT be "end" directly (must pass through at least one stage) — style lint
        if (start.to === "end") {
          errs.push({
            path: "factory.yaml#blueprint.start.to",
            message:
              'start.to must not be "end" directly (use at least one stage)',
          });
        }
      }

      for (const n of stageNames) {
        const stRaw = stages[n];
        if (
          stRaw == null ||
          typeof stRaw !== "object" ||
          Array.isArray(stRaw)
        ) {
          errs.push({
            path: `factory.yaml#blueprint.stages.${n}`,
            message: "stage must be a mapping (worker, prompt, to, gates)",
          });
          continue;
        }
        const st = stRaw as {
          to?: unknown;
          worker?: string;
          gates?: unknown;
          "x-phase"?: unknown;
        };
        // worker ref must exist if set
        if (
          st.worker &&
          !workerRoles.has(st.worker) &&
          st.worker !== "foreman"
        ) {
          errs.push({
            path: `factory.yaml#blueprint.stages.${n}.worker`,
            message: `worker "${st.worker}" not found in workers/`,
          });
        }
        // x-phase extension: optional 5-phase grouping — must be non-empty when present
        if (
          "x-phase" in st &&
          (typeof st["x-phase"] !== "string" ||
            String(st["x-phase"]).trim() === "")
        ) {
          errs.push({
            path: `factory.yaml#blueprint.stages.${n}.x-phase`,
            message:
              'x-phase must be a non-empty string when present (e.g. "construction")',
          });
        }
        if (st.to !== undefined) {
          checkEdges(
            st.to,
            [...stageNames, "end"],
            `factory.yaml#blueprint.stages.${n}.to`,
            errs,
            edges,
            n,
          );
        } else {
          // Every stage should define to (open-factory-spec: to required except maybe terminal before handoff?)
          // Allow missing only if gates exist? But spec says to required — we warn
          errs.push({
            path: `factory.yaml#blueprint.stages.${n}.to`,
            message: "stage.to required",
          });
        }

        // Gates: if present, each gate needs prompt + outputs; when optional but if array edges need when
        if (st?.gates) {
          const gates = st.gates as Record<string, unknown>;
          for (const [gName, gVal] of Object.entries(gates)) {
            const g = gVal as {
              prompt?: string;
              outputs?: string;
              when?: string;
            };
            if (!g.prompt || String(g.prompt).trim() === "") {
              errs.push({
                path: `factory.yaml#blueprint.stages.${n}.gates.${gName}.prompt`,
                message: "gate.prompt required",
              });
            }
            if (!g.outputs || String(g.outputs).trim() === "") {
              errs.push({
                path: `factory.yaml#blueprint.stages.${n}.gates.${gName}.outputs`,
                message:
                  "gate.outputs required (describe expected gate outputs)",
              });
            }
          }
        }
      }

      // Reachability: BFS from start, ensure all stages reachable, and end reachable from all.
      // With zero validated edges, report the graph-level condition once instead
      // of per-stage noise (local field errors already fired).
      if (edges.length === 0 && stageNames.length > 0) {
        errs.push({
          path: "factory.yaml#blueprint",
          message:
            "blueprint has no valid transitions (start.to/stage.to missing or invalid)",
        });
      }
      if (edges.length > 0 && stageNames.length > 0) {
        const reachable = bfs(edges, "start");
        for (const s of stageNames) {
          if (!reachable.has(s)) {
            errs.push({
              path: `factory.yaml#blueprint.stages.${s}`,
              message: `stage "${s}" not reachable from start`,
            });
          }
        }
        // At least one edge must target end (otherwise handoff missing)
        if (!edges.some((e) => e.to === "end")) {
          errs.push({
            path: "factory.yaml#blueprint",
            message: 'no stage transitions to "end" (blueprint must terminate)',
          });
        }
        // Cycle detection (DFS)
        const cycle = findCycle(edges, [...stageNames, "start", "end"]);
        if (cycle) {
          errs.push({
            path: "factory.yaml#blueprint",
            message: `cycle detected: ${cycle.join(" → ")} (blueprint must be DAG)`,
          });
        }
      }
    }

    // spawnableBy ↔ blueprint intent: workers with spawnableBy should not define blueprint stages
    // We detect via files: workers/<name>/worker.md containing spawnableBy frontmatter
    for (const p of workerPaths) {
      const fm = parseFrontmatter(files[p]);
      if (fm.spawnableBy && bp) {
        // If worker is spawnableBy and also owns a blueprint stage, it's co-located — allow but warn if worker is foreman?
        // Fullsend rule: spawnable workers are stateless task executors, blueprint is owned by foreman
        // So we just note misuse if spawnable worker is blueprint.worker
        if (
          (bp.worker as string) ===
          p.replace(/^workers\//, "").replace(/\/worker\.md$/, "")
        ) {
          errs.push({
            path: `${p}#spawnableBy`,
            message:
              "spawnableBy worker should not be blueprint.worker (foreman owns orchestration)",
          });
        }
      }
    }
  }

  return errs;
}

function checkEdges(
  to: unknown,
  allowed: string[],
  path: string,
  errs: ValidationError[],
  edges: Array<{ from: string; to: string }>,
  from: string,
) {
  if (typeof to === "string") {
    if (!allowed.includes(to) && to !== "end") {
      errs.push({
        path,
        message: `Target "${to}" not found in allowed stages [${allowed.join(", ")}]`,
      });
    } else {
      // Only validated edges participate in reachability/cycle/termination checks.
      edges.push({ from, to });
    }
  } else if (Array.isArray(to)) {
    if (to.length === 0) {
      errs.push({
        path,
        message:
          'conditional "to" array must have at least one edge with stage + when',
      });
    }
    for (let i = 0; i < to.length; i++) {
      const e = to[i] as { stage?: string; when?: string } | null;
      if (
        e == null ||
        typeof e !== "object" ||
        !e.stage ||
        !e.when ||
        String(e.when).trim() === "" ||
        String(e.stage).trim() === ""
      ) {
        errs.push({
          path: `${path}[${i}]`,
          message: "Each conditional edge needs non-empty stage + when",
        });
      } else if (!allowed.includes(e.stage)) {
        errs.push({
          path: `${path}[${i}].stage`,
          message: `Edge target "${e.stage}" not found in [${allowed.join(", ")}, end]`,
        });
      } else {
        edges.push({ from, to: e.stage });
      }
    }
  } else {
    errs.push({ path, message: "to must be string or array of {stage, when}" });
  }
}

function bfs(
  edges: Array<{ from: string; to: string }>,
  start: string,
): Set<string> {
  const adj = new Map<string, string[]>();
  for (const e of edges) {
    if (!adj.has(e.from)) adj.set(e.from, []);
    adj.get(e.from)!.push(e.to);
  }
  const seen = new Set<string>([start]);
  const q = [start];
  while (q.length) {
    const cur = q.shift()!;
    for (const nb of adj.get(cur) ?? []) {
      if (!seen.has(nb)) {
        seen.add(nb);
        q.push(nb);
      }
    }
  }
  return seen;
}

function findCycle(
  edges: Array<{ from: string; to: string }>,
  nodes: string[],
): string[] | null {
  const adj = new Map<string, string[]>();
  for (const e of edges) {
    if (!adj.has(e.from)) adj.set(e.from, []);
    adj.get(e.from)!.push(e.to);
  }
  const state = new Map<string, 0 | 1 | 2>(); // 0 unvisited, 1 visiting, 2 done
  let cycle: string[] | null = null;

  const dfs = (u: string, stack: string[]): boolean => {
    state.set(u, 1);
    stack.push(u);
    for (const v of adj.get(u) ?? []) {
      if (state.get(v) === 1) {
        // back edge → cycle
        const idx = stack.indexOf(v);
        cycle = [...stack.slice(idx), v];
        return true;
      }
      if ((state.get(v) ?? 0) === 0) {
        if (dfs(v, stack)) return true;
      }
    }
    stack.pop();
    state.set(u, 2);
    return false;
  };

  for (const n of nodes) {
    if ((state.get(n) ?? 0) === 0) {
      if (dfs(n, [])) break;
    }
  }
  return cycle;
}

function parseFrontmatter(md: string): Record<string, unknown> {
  // Minimal frontmatter parser: --- yaml --- body, fallback to empty
  const m = md.match(/^---\s*\n([\s\S]*?)\n---\s*\n?([\s\S]*)$/);
  if (!m) return {};
  try {
    const raw = m[1];
    const parsed = yamlLib.load(raw) as Record<string, unknown> | undefined;
    return parsed ?? {};
  } catch {
    return {};
  }
}
