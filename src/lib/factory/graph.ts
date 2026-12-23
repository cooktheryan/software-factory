import type { Blueprint, FactoryGraph, GraphEdge, GraphNode } from './types'

export function deriveGraph(blueprint: Blueprint | undefined): FactoryGraph | undefined {
  if (!blueprint?.stages) return undefined
  const nodes: GraphNode[] = []
  const edges: GraphEdge[] = []

  nodes.push({ id: 'start', label: 'Start', type: 'start' })

  for (const [name, stage] of Object.entries(blueprint.stages)) {
    nodes.push({
      id: name,
      label: stage.displayName ?? name,
      type: stage.stages ? 'scope' : 'stage',
      worker: stage.worker,
      gates: stage.gates ? Object.keys(stage.gates) : undefined,
    })
  }
  nodes.push({ id: 'end', label: 'End', type: 'end' })

  const addEdges = (from: string, to: Blueprint['start']['to']) => {
    if (typeof to === 'string') {
      edges.push({ id: `${from}->${to}`, source: from, target: to, isConditional: false })
    } else if (Array.isArray(to)) {
      for (const e of to) {
        edges.push({ id: `${from}->${e.stage}`, source: from, target: e.stage, when: e.when, isConditional: true })
      }
    }
  }

  addEdges('start', blueprint.start.to)
  for (const [name, stage] of Object.entries(blueprint.stages)) {
    if (stage.to) addEdges(name, stage.to as never)
  }

  return { nodes, edges }
}

// Horizontal layout with cycle bound and unreachable node handling.
export function layoutGraph(graph: FactoryGraph): FactoryGraph {
  const layers = new Map<string, number>()
  layers.set('start', 0)
  const maxIter = 100
  for (let iter = 0; iter < maxIter; iter++) {
    let progress = false
    for (const e of graph.edges) {
      const sl = layers.get(e.source) ?? 0
      const tl = layers.get(e.target)
      if (tl === undefined || tl <= sl) {
        if (sl + 1 < maxIter) {
          layers.set(e.target, sl + 1)
          progress = true
        }
      }
    }
    if (!progress) break
  }
  // Ensure every node has a layer (unreachable nodes go to max+1)
  let maxLayer = Math.max(...layers.values(), 0)
  for (const n of graph.nodes) {
    if (!layers.has(n.id)) {
      maxLayer += 1
      layers.set(n.id, maxLayer)
    }
  }
  const layerBuckets = new Map<number, string[]>()
  for (const [id, l] of layers) {
    if (!layerBuckets.has(l)) layerBuckets.set(l, [])
    layerBuckets.get(l)!.push(id)
  }
  // Ensure all nodes present in some bucket (unreachable handled above)
  const nodeW = 160, nodeH = 56, hGap = 80, vGap = 24
  const nodes = graph.nodes.map((n) => {
    const layer = layers.get(n.id) ?? maxLayer
    const bucket = layerBuckets.get(layer) ?? [n.id]
    let idx = bucket.indexOf(n.id)
    if (idx === -1) {
      // Fallback: place at end of bucket
      idx = bucket.length
      bucket.push(n.id)
    }
    return {
      ...n,
      x: 40 + layer * (nodeW + hGap),
      y: 60 + idx * (nodeH + vGap) + (layer % 2 === 0 ? 0 : 8),
      width: n.type === 'start' || n.type === 'end' ? 48 : nodeW,
      height: n.type === 'start' || n.type === 'end' ? 48 : nodeH,
    }
  })
  return { nodes, edges: graph.edges }
}
