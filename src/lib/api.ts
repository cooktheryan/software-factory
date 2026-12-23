import type { Factory, FactorySummary, ValidationError } from './factory/types'

async function j<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.text()
    throw new Error(`${res.status} ${res.statusText}: ${body.slice(0, 500)}`)
  }
  return res.json() as Promise<T>
}

export async function listFactories(): Promise<FactorySummary[]> {
  const r = await fetch('/api/v1/factories')
  return j<{ items: FactorySummary[] }>(r).then((d) => d.items)
}

export async function getFactory(name: string): Promise<Factory> {
  const r = await fetch(`/api/v1/factories/${encodeURIComponent(name)}`)
  return j<Factory>(r)
}

export async function createFactory(payload: { name: string; displayName?: string; files: Record<string, string> }): Promise<Factory> {
  const r = await fetch('/api/v1/factories', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(payload) })
  return j<Factory>(r)
}

export async function updateFactory(name: string, files: Record<string, string>): Promise<Factory> {
  const r = await fetch(`/api/v1/factories/${encodeURIComponent(name)}`, { method: 'PUT', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ files }) })
  return j<Factory>(r)
}

export async function deleteFactory(name: string): Promise<void> {
  const r = await fetch(`/api/v1/factories/${encodeURIComponent(name)}`, { method: 'DELETE' })
  if (!r.ok) throw new Error(await r.text())
}

export async function validateFactory(files: Record<string, string>): Promise<{ valid: boolean; errors: ValidationError[]; graph?: unknown; components?: unknown }> {
  const r = await fetch('/api/v1/validate', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ files }) })
  return j(r)
}
