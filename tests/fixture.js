export function skeletonPayload() {
  return {
    schemaVersion: 'flow-skeleton.v1',
    requestId: 'mock-test-0001',
    direction: 'ltr',
    responseTimeMs: 12.5,
    serverTime: '2026-12-05T00:00:00Z',
    canvas: { width: 960, height: 600, grid: 20, logicalOrigin: 'inline-start' },
    nodes: [
      { id: 'intake', kind: 'event', label: '接入请求', code: 'FLOW_INTAKE', status: 'ACTIVE', x: 48, y: 196, width: 178, height: 104, lane: 'discovery', description: 'start' },
      { id: 'triage', kind: 'process', label: '分诊评估', code: 'FLOW_TRIAGE', status: 'ACTIVE', x: 286, y: 196, width: 188, height: 104, lane: 'discovery', description: 'triage' },
      { id: 'review', kind: 'decision', label: '人工复核', code: 'FLOW_REVIEW', status: 'DRAFT', x: 548, y: 72, width: 190, height: 104, lane: 'governance', description: 'review' },
      { id: 'approve', kind: 'process', label: '快速批准', code: 'FLOW_APPROVE', status: 'ACTIVE', x: 548, y: 322, width: 190, height: 104, lane: 'governance', description: 'approve' },
      { id: 'publish', kind: 'terminal', label: '发布结果', code: 'FLOW_PUBLISH', status: 'ARCHIVED', x: 778, y: 196, width: 154, height: 104, lane: 'delivery', description: 'end' },
    ],
    edges: [
      { id: 'e1', source: 'intake', target: 'triage', label: '登记', code: 'E1', directionHint: 'logical-forward' },
      { id: 'e2', source: 'triage', target: 'review', label: '高风险', code: 'E2', directionHint: 'logical-forward' },
      { id: 'e3', source: 'triage', target: 'approve', label: '低风险', code: 'E3', directionHint: 'logical-forward' },
      { id: 'e4', source: 'review', target: 'publish', label: '通过', code: 'E4', directionHint: 'logical-forward' },
      { id: 'e5', source: 'approve', target: 'publish', label: '通过', code: 'E5', directionHint: 'logical-forward' },
    ],
    statuses: [
      { id: 's1', nodeId: 'intake', value: 'ACTIVE', tone: 'positive' },
      { id: 's2', nodeId: 'triage', value: 'ACTIVE', tone: 'positive' },
      { id: 's3', nodeId: 'review', value: 'DRAFT', tone: 'warning' },
      { id: 's4', nodeId: 'approve', value: 'ACTIVE', tone: 'positive' },
      { id: 's5', nodeId: 'publish', value: 'ARCHIVED', tone: 'neutral' },
    ],
    panels: [{ id: 'inspector', side: 'inline-end', title: '节点检查器', fields: ['id', 'status'] }],
    menus: [{ id: 'canvas-menu', trigger: '更多', align: 'inline-start', items: ['同步两个视图'] }],
  };
}
