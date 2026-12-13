// Unit tests for SPEC-014 (6-layer hybrid graph layout and perspectives)
import { describe, expect, it } from 'vitest';
import type { AssuranceReport, ReqAssurance, StoryAssurance } from './api';
import { buildAssuranceGraph, collectLineage } from './graphLayout';

const reqFunc: ReqAssurance = {
  req: {
    id: 'r1',
    key: 'REQ-001',
    item_type: 'req',
    title: '全文検索',
    body_md: '',
    status: 'approved',
    component: 'db',
    priority: 1,
    created_by: 'sys',
    created_at: '',
    updated_at: '',
  },
  story_keys: ['STORY-002'],
  adrs: [],
  passed_specs: 1,
  total_specs: 1,
  health_status: 'verified',
  specs: [
    {
      spec: {
        id: 's1',
        key: 'SPEC-001',
        item_type: 'spec',
        title: 'FTS5検索',
        body_md: '',
        status: 'approved',
        component: 'db',
        priority: 1,
        created_by: 'sys',
        created_at: '',
        updated_at: '',
      },
      req_keys: ['REQ-001'],
      adr_keys: [],
      ears: {
        spec_key: 'SPEC-001',
        clauses: [],
        valid: true,
        error_count: 0,
        warning_count: 0,
        summary: 'OK',
      },
      implementations: [
        {
          spec_key: 'SPEC-001',
          file: 'internal/db/db.go',
          line: 10,
          symbol: 'SearchSimilar',
          start_line: 8,
          snippet: '',
          is_test: false,
        },
      ],
      tests: [
        {
          spec_key: 'SPEC-001',
          file: 'internal/db/db_test.go',
          line: 20,
          symbol: 'TestSearchSimilar',
          start_line: 18,
          snippet: '',
          is_test: true,
          status: 'pass',
          duration_ms: 1.5,
        },
      ],
      assurance_status: 'verified',
    },
  ],
};

const reqDirect: ReqAssurance = {
  req: {
    id: 'r4',
    key: 'REQ-004',
    item_type: 'req',
    title: 'Windows単一バイナリ運用',
    body_md: '',
    status: 'approved',
    component: 'ops',
    priority: 2,
    created_by: 'sys',
    created_at: '',
    updated_at: '',
  },
  story_keys: [],
  adrs: [],
  passed_specs: 1,
  total_specs: 1,
  health_status: 'verified',
  specs: [
    {
      spec: {
        id: 's7',
        key: 'SPEC-007',
        item_type: 'spec',
        title: '設定優先順位読み込み',
        body_md: '',
        status: 'approved',
        component: 'config',
        priority: 1,
        created_by: 'sys',
        created_at: '',
        updated_at: '',
      },
      req_keys: ['REQ-004'],
      adr_keys: [],
      ears: {
        spec_key: 'SPEC-007',
        clauses: [],
        valid: true,
        error_count: 0,
        warning_count: 0,
        summary: 'OK',
      },
      implementations: [],
      tests: [],
      assurance_status: 'warning',
    },
  ],
};

const story2: StoryAssurance = {
  story: {
    id: 'st2',
    key: 'STORY-002',
    item_type: 'story',
    title: '日本語検索と影響範囲把握',
    body_md: '',
    status: 'approved',
    component: 'db',
    priority: 1,
    created_by: 'sys',
    created_at: '',
    updated_at: '',
  },
  requirements: [reqFunc],
  passed_specs: 1,
  total_specs: 1,
  health_status: 'verified',
};

const sampleReport: AssuranceReport = {
  product: {
    loaded: true,
    source_file: 'specs/product.md',
    name: 'Demiurge',
    tagline: 'QA Platform',
    version: '1.0.0',
    repo_url: '',
    purpose: '仕様と実装の乖離をゼロにする',
    personas: [],
    principles: [],
    non_goals: [],
    body_md: '',
  },
  summary: {
    total_stories: 1,
    total_reqs: 2,
    total_specs: 2,
    total_adrs: 0,
    ears_valid_specs: 2,
    impl_covered: 1,
    test_covered: 1,
    live_tests_total: 1,
    live_tests_passed: 1,
    live_tests_failed: 0,
    assurance_score: 100,
  },
  stories: [story2],
  direct_requirements: [reqDirect],
  requirements: [reqFunc, reqDirect],
  unlinked_specs: [],
  orphan_keys: [],
  repo_root: '.',
  specs_dir: 'specs',
  last_static_scan_at: '',
  live_run_status: 'passed',
  live_run_duration_ms: 10,
};

describe('buildAssuranceGraph (6-layer hybrid & 3 perspectives)', () => {
  it('builds 6-layer hybrid graph with Story chain and direct Product->REQ edge', () => {
    const g = buildAssuranceGraph(sampleReport, sampleReport.requirements, [], 'all');
    expect(g.columns.map((c) => c.layer)).toEqual([
      'product',
      'story',
      'req',
      'spec',
      'impl',
      'test',
    ]);
    expect(g.nodes.some((n) => n.id === 'story:STORY-002')).toBe(true);
    expect(g.edges.some((e) => e.from === 'product' && e.to === 'story:STORY-002')).toBe(true);
    expect(g.edges.some((e) => e.from === 'story:STORY-002' && e.to === 'req:REQ-001')).toBe(true);
    expect(
      g.edges.some((e) => e.from === 'product' && e.to === 'req:REQ-004' && e.direct === true),
    ).toBe(true);

    const lineage = collectLineage('spec:SPEC-001', g.edges);
    expect(lineage.nodeIds.has('product')).toBe(true);
    expect(lineage.nodeIds.has('story:STORY-002')).toBe(true);
    expect(lineage.nodeIds.has('req:REQ-001')).toBe(true);
    expect(lineage.nodeIds.has('impl:SPEC-001:0')).toBe(true);
    expect(lineage.nodeIds.has('test:SPEC-001:0')).toBe(true);
  });

  it('switches cleanly between user perspective (4 layers) and dev perspective (4 layers)', () => {
    const userG = buildAssuranceGraph(sampleReport, sampleReport.requirements, [], 'user');
    expect(userG.columns.map((c) => c.layer)).toEqual(['product', 'story', 'req', 'spec']);
    expect(userG.nodes.some((n) => n.layer === 'impl' || n.layer === 'test')).toBe(false);

    const devG = buildAssuranceGraph(sampleReport, sampleReport.requirements, [], 'dev');
    expect(devG.columns.map((c) => c.layer)).toEqual(['req', 'spec', 'impl', 'test']);
    expect(devG.nodes.some((n) => n.layer === 'product' || n.layer === 'story')).toBe(false);
    expect(devG.nodes.some((n) => n.id === 'req:REQ-001')).toBe(true);
    expect(devG.nodes.some((n) => n.id === 'req:REQ-004')).toBe(true);
  });
});
