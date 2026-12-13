import { describe, expect, it } from 'vitest';
import type { AssuranceReport } from './api';
import { buildAssuranceGraph, collectLineage } from './graphLayout';

function sampleReport(): AssuranceReport {
  return {
    product: {
      loaded: true,
      source_file: 'specs/product.md',
      name: 'Demiurge',
      tagline: 'Assurance Platform',
      version: '1.0.0',
      repo_url: '',
      purpose: '仕様と実装の乖離をゼロにする品質保証基盤',
      personas: [],
      principles: [],
      non_goals: [],
      body_md: '',
    },
    summary: {
      total_reqs: 1,
      total_specs: 1,
      total_adrs: 0,
      ears_valid_specs: 1,
      impl_covered: 1,
      test_covered: 1,
      live_tests_total: 1,
      live_tests_passed: 1,
      live_tests_failed: 0,
      assurance_score: 100,
    },
    requirements: [
      {
        req: {
          id: '1',
          key: 'REQ-001',
          item_type: 'req',
          title: '検索基盤',
          body_md: '',
          status: 'approved',
          component: 'db',
          priority: 1,
          created_by: 'test',
          created_at: '',
          updated_at: '',
        },
        adrs: [],
        passed_specs: 1,
        total_specs: 1,
        health_status: 'verified',
        specs: [
          {
            spec: {
              id: '2',
              key: 'SPEC-001',
              item_type: 'spec',
              title: 'FTS5 検索',
              body_md: '',
              status: 'approved',
              component: 'db',
              priority: 1,
              created_by: 'test',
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
              summary: 'PASS',
            },
            implementations: [
              {
                spec_key: 'SPEC-001',
                file: 'internal/db/db.go',
                line: 100,
                symbol: 'SearchSimilar',
                start_line: 98,
                snippet: '',
                is_test: false,
                duration_ms: 0,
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
                duration_ms: 1.2,
              },
            ],
            assurance_status: 'verified',
          },
        ],
      },
    ],
    unlinked_specs: [],
    orphan_keys: [],
    repo_root: '.',
    specs_dir: 'specs',
    last_static_scan_at: '',
    live_run_status: 'passed',
    live_run_duration_ms: 100,
  };
}

describe('Assurance 5-layer node graph layout', () => {
  it('lays out all 5 layers left-to-right and connects Product -> REQ -> SPEC -> Impl -> Test', () => {
    const rep = sampleReport();
    const g = buildAssuranceGraph(rep, rep.requirements, rep.unlinked_specs);

    expect(g.columns).toHaveLength(5);
    expect(g.nodes).toHaveLength(5);
    expect(g.edges).toHaveLength(4);

    const byLayer = Object.fromEntries(g.nodes.map((n) => [n.layer, n]));
    expect(byLayer.product.x).toBeLessThan(byLayer.req.x);
    expect(byLayer.req.x).toBeLessThan(byLayer.spec.x);
    expect(byLayer.spec.x).toBeLessThan(byLayer.impl.x);
    expect(byLayer.impl.x).toBeLessThan(byLayer.test.x);
  });

  it('traces full upstream and downstream lineage from any middle node', () => {
    const rep = sampleReport();
    const g = buildAssuranceGraph(rep, rep.requirements, rep.unlinked_specs);
    const lin = collectLineage('spec:SPEC-001', g.edges);

    expect(lin.nodeIds.has('product')).toBe(true);
    expect(lin.nodeIds.has('req:REQ-001')).toBe(true);
    expect(lin.nodeIds.has('spec:SPEC-001')).toBe(true);
    expect(lin.nodeIds.has('impl:SPEC-001:0')).toBe(true);
    expect(lin.nodeIds.has('test:SPEC-001:0')).toBe(true);
    expect(lin.edgeIds.size).toBe(4);
  });
});
