import { Cube, MagnifyingGlass } from '@phosphor-icons/react'
import { useMemo, useState } from 'react'
import { Card, EmptyState, PageHeader, ProviderMark, SearchInput, StatusDot } from '../components/ui'
import { providerLabel } from '../data'
import type { ModelOption } from '../types'

export function ModelsPage({ models }: { models: ModelOption[] }) {
  const [search, setSearch] = useState('')
  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase()
    if (!query) return models
    return models.filter((model) =>
      `${model.id} ${model.label} ${providerLabel(model.provider)}`.toLowerCase().includes(query),
    )
  }, [models, search])

  return (
    <div className="page-stack">
      <PageHeader
        title="可用模型"
        description="当前个人账号可使用的平台模型和自由上游模型。平台模型通过 Syntropy App 授权使用。"
      />
      <div className="summary-strip" aria-label="可用模型概览">
        <div><span>模型总数</span><strong>{models.length}</strong></div>
        <div><span>平台模型</span><strong>{models.filter((model) => model.sources?.includes('platform')).length}</strong></div>
        <div><span>自由上游</span><strong>{models.filter((model) => model.sources?.includes('personal')).length}</strong></div>
      </div>
      <Card className="table-card">
        <div className="table-toolbar">
          <SearchInput value={search} onChange={setSearch} placeholder="搜索模型或 Provider" label="搜索可用模型" />
          <StatusDot tone="success">{filtered.length} 个可用模型</StatusDot>
        </div>
        {filtered.length === 0 ? (
          <EmptyState
            icon={models.length ? MagnifyingGlass : Cube}
            title={models.length ? '没有匹配的模型' : '当前没有可用模型'}
            description={models.length ? '调整搜索条件后重试。' : '请联系管理员开放平台模型，或添加一个自由上游。'}
          />
        ) : (
          <div className="table-wrap">
            <table className="data-table responsive-table">
              <thead><tr><th>模型</th><th>Provider</th><th>来源</th><th>上下文</th><th>能力</th></tr></thead>
              <tbody>
                {filtered.map((model) => (
                  <tr key={model.id}>
                    <td data-label="模型"><div className="user-cell"><ProviderMark provider={model.provider} size="sm" /><div><strong>{model.label}</strong><span className="mono">{model.id}</span></div></div></td>
                    <td data-label="Provider">{providerLabel(model.provider)}</td>
                    <td data-label="来源"><div className="tag-row">{model.sources?.map((source) => <span className="tag" key={source}>{source === 'platform' ? '平台模型' : '自由上游'}</span>)}</div></td>
                    <td data-label="上下文">{model.context || '—'}</td>
                    <td data-label="能力">{model.abilities.length ? model.abilities.join(' · ') : '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  )
}
