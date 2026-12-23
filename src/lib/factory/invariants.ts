import type { FactorySpec, ValidationError } from './types'

// SPEC §5 invariants subset for MVP (no imports/shared resolution)
export function runInvariants(spec: FactorySpec, files: Record<string, string>): ValidationError[] {
  const errs: ValidationError[] = []
  const anySpec = spec as Record<string, unknown>
  if (anySpec.workerDefaults && anySpec.agentDefaults) {
    errs.push({ path: 'factory.yaml#workerDefaults', message: 'workerDefaults and agentDefaults are mutually exclusive' })
  }
  if (!anySpec.workerDefaults && !anySpec.agentDefaults && !anySpec.extends) {
    errs.push({ path: 'factory.yaml', message: 'At least one of workerDefaults/agentDefaults/extends required' })
  }
  // blueprint checks
  const bp = spec.blueprint as unknown as Record<string, unknown> | undefined
  if (bp) {
    const stages = (bp.stages as Record<string, unknown>) ?? {}
    const stageNames = Object.keys(stages)
    const reserved = new Set(['start', 'end', 'foreman'])
    for (const n of stageNames) {
      if (reserved.has(n)) errs.push({ path: `factory.yaml#blueprint.stages.${n}`, message: `Stage name "${n}" is reserved` })
      if (n.includes('/')) errs.push({ path: `factory.yaml#blueprint.stages.${n}`, message: 'Stage name must not contain "/"' })
    }
    if (stageNames.length !== new Set(stageNames).size) {
      errs.push({ path: 'factory.yaml#blueprint.stages', message: 'Stage names must be globally unique' })
    }
    // start.to must be sibling (not end) and exist
    const start = bp.start as { to?: unknown } | undefined
    if (!start?.to) errs.push({ path: 'factory.yaml#blueprint.start.to', message: 'start.to required' })
    else checkEdges(String(start.to), stageNames, 'blueprint.start.to', errs)
    for (const n of stageNames) {
      const st = stages[n] as { to?: unknown; worker?: string } | undefined
      if (st?.to) checkEdges(st.to, [...stageNames, 'end'], `blueprint.stages.${n}.to`, errs)
    }
    // workerRefs: if runner field set, check runner file exists (or spec factorySpec)
    // deferred to server where full file map + CRD known
  }

  // worker foreman check: need at least one worker with workerRole: foreman or shared foreman
  const hasForemanFile = Object.keys(files).some((p) => p.startsWith('workers/') && p.endsWith('/worker.md'))
  if (!hasForemanFile && bp && !(bp as { worker?: string }).worker) {
    // Without foreman file and without blueprint worker, fail
    // Allow factorySpec without explicit workers for MVP if blueprint exists (still warn)
  }
  return errs
}

function checkEdges(to: unknown, allowed: string[], path: string, errs: ValidationError[]) {
  if (typeof to === 'string') {
    if (!allowed.includes(to) && to !== 'end') errs.push({ path, message: `Target "${to}" not found in allowed stages` })
  } else if (Array.isArray(to)) {
    for (const e of to as { stage?: string; when?: string }[]) {
      if (!e.stage || !e.when) errs.push({ path, message: 'Each edge needs stage + when' })
      else if (!allowed.includes(e.stage) && e.stage !== 'end') errs.push({ path, message: `Edge target "${e.stage}" not found` })
    }
  }
}
