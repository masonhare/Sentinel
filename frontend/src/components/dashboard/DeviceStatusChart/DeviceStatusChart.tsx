import { PieChart, Pie, ResponsiveContainer } from 'recharts'
import { mockDeviceStatus } from '../../../data/mockData'
import './DeviceStatusChart.css'

const statusColors = {
    online: 'var(--ok)',
    anomalous: 'var(--watch)',
    offline: 'var(--text-muted)'
}

function DeviceStatusChart() {
    const total = mockDeviceStatus.reduce((sum, slice) => sum + slice.count, 0)
    const slices = mockDeviceStatus.map((slice) => ({ ...slice, fill: statusColors[slice.status]}))

    return (
        <section className='statusChart'>
            <h2 className='statusChartTitle'>Device Status</h2>

            <div className='statusChartRing'>
                <ResponsiveContainer width="100%" height={180}>
                    <PieChart>
                        <Pie
                        data={slices}
                        dataKey="count"
                        nameKey="label"
                        innerRadius={60}
                        outerRadius={78}
                        stroke="none"
                        />
                    </PieChart>
                </ResponsiveContainer>

                <div className='statusChartTotal'>
                    <span className='statusChartTotalValue'>{total}</span>
                    <span className='statusChartTotalLabel'>TOTAL</span>
                </div>
            </div>
            <ul className='statusChartLegend'>
                {mockDeviceStatus.map((slice) => (
                    <li key={slice.status} className='statusChartLegendRow'>
                        <span className='statusChartDot' style={{background: statusColors[slice.status]}}></span>
                        <span className='statusChartLegendLabel'>{slice.label}</span>
                        <span className='statusChartLegendCount'>{slice.count}</span>
                    </li>
                ))}
            </ul>
          
        </section>
    )
}

export default DeviceStatusChart