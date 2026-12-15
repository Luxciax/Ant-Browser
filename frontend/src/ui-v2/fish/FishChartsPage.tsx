import { AreaChartExample, BarChartExample, ComposedChartExample, LineChartExample, PieChartExample } from '../../modules/charts/components'
import './fish-modules.css'

const demos = [
  ['柱状图', '比较离散分类数据', BarChartExample],
  ['折线图', '观察连续趋势', LineChartExample],
  ['饼图', '查看占比结构', PieChartExample],
  ['面积图', '强调累计趋势', AreaChartExample],
] as const

export function FishChartsPage() {
  return (
    <div className="bp-content">
      <section className="bp-hero">
        <div>
          <h1>数据看板</h1>
          <p>响应式数据可视化组件展示，自动适配 8 套暖冷主题色彩与明暗对比度。</p>
        </div>
        <div className="bp-kpi-strip">
          <div className="bp-kpi-pill"><span>图表组件</span><strong>5</strong></div>
          <div className="bp-kpi-pill sage"><span>主题联动</span><strong>8 套</strong></div>
        </div>
      </section>

      <div className="bp-grid-2" style={{ marginBottom: 14 }}>
        {demos.map(([title, desc, Chart]) => (
          <section className="bp-surface" key={title}>
            <div className="bp-surface-head">
              <div className="bp-surface-head-title">
                <strong>{title}</strong>
                <span>{desc}</span>
              </div>
            </div>
            <div className="bp-surface-body">
              <div className="fish-chart-canvas"><Chart /></div>
            </div>
          </section>
        ))}
      </div>

      <section className="bp-surface">
        <div className="bp-surface-head">
          <div className="bp-surface-head-title">
            <strong>复合图表</strong>
            <span>在同一坐标系中组合多个指标维度。</span>
          </div>
        </div>
        <div className="bp-surface-body">
          <div className="fish-chart-canvas tall"><ComposedChartExample /></div>
        </div>
      </section>
    </div>
  )
}
