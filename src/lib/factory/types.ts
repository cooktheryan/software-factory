// Mirrors open-factory-spec v0.2.0 factory.yaml + derived types for UI.

export type FactoryPhase = 'Pending' | 'Validating' | 'Planned' | 'Building' | 'Gating' | 'Ready' | 'Failed'
export type GuardPolicy = 'strict' | 'relaxed' | 'off'
export interface FactoryIntentSpec { uuid?: string; dirName?: string; scope?: string; repos?: string[] }
export interface SensorSpec { stage: string; sensor: string; blocking?: boolean }

export interface FactoryCondition {
  type: 'Valid' | 'Ready' | 'Degraded'
  status: 'True' | 'False' | 'Unknown'
  reason?: string
  message?: string
  lastTransitionTime?: string
}

export interface FactorySummary {
  name: string
  displayName?: string
  description?: string
  phase: FactoryPhase
  conditions: FactoryCondition[]
  components: { workers: number; runners: number; automations: number; webhooks: number; stages: number }
  creationTimestamp: string
  uid: string
}

export interface Factory extends FactorySummary {
  spec: {
    displayName?: string
    description?: string
    space?: string
    intent?: FactoryIntentSpec
    guardPolicy?: GuardPolicy
    rules?: string[]
    sensors?: SensorSpec[]
    knowledgeConfigMapRef?: { name: string; namespace?: string; key?: string }
    source: {
      inline?: { files: Record<string, string> }
      configMapRef?: { name: string; namespace?: string; key?: string }
    }
    factorySpec?: FactorySpec
  }
  status: {
    conditions: FactoryCondition[]
    phase: FactoryPhase
    observedGeneration?: number
    factoryHash?: string
    components: FactorySummary['components']
    blueprintGraph?: FactoryGraph
    validationErrors: ValidationError[]
    space?: string
    intent?: { uuid?: string; dirName?: string; scope?: string }
    verificationGates?: { gate1?: { state?: string }; gate2?: { state?: string }; gate3?: { state?: string } }
  }
}

export interface ValidationError {
  path: string
  message: string
  schemaRef?: string
}

// Minimal FactorySpec shape (preserved unknown fields allowed server-side)
export interface FactorySpec {
  schemaVersion: '0.2.0'
  name: string
  description?: string
  repositories: { owner: string; name: string; codeForge?: string; deferred?: boolean }[]
  workerDefaults?: WorkerDefaults
  agentDefaults?: WorkerDefaults
  blueprint?: Blueprint
  [k: string]: unknown
}

export interface WorkerDefaults {
  model?: string
  harness?: { type: string; model?: string; reasoningLevel?: string | null; auth?: unknown }
  runner?: string
  secrets?: string[]
  mcpServers?: Record<string, unknown>
  hooks?: unknown[]
}

export interface Blueprint {
  worker: string
  start: { to: string | { stage: string; when: string }[] }
  stages: Record<string, BlueprintStage>
  extends?: string
  params?: Record<string, unknown>
  staffing?: Record<string, string>
}

export interface BlueprintStage {
  worker?: string
  prompt?: string | { file: string }
  inputs?: string
  outputs?: string
  gates?: Record<string, { when?: string; prompt: string; outputs: string }>
  to: string | { stage: string; when: string }[]
  displayName?: string
  description?: string
  // spec-compliant ^x- extension: aidlc 5-phase grouping (init/idea/inception/construction/operation)
  'x-phase'?: string
  // nested scope
  start?: { to: string | { stage: string; when: string }[] }
  stages?: Record<string, BlueprintStage>
  extends?: string
}

export interface FactoryGraph {
  nodes: GraphNode[]
  edges: GraphEdge[]
}

export interface GraphNode {
  id: string
  label: string
  type: 'start' | 'stage' | 'end' | 'scope'
  worker?: string
  gates?: string[]
  x?: number
  y?: number
  width?: number
  height?: number
}

export interface GraphEdge {
  id: string
  source: string
  target: string
  when?: string
  isConditional: boolean
}
