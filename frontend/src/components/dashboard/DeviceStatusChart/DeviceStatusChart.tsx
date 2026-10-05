import { PieChart, Pie, ResponsiveContainer } from 'recharts'
import './DeviceStatusChart.css'
import type { ApiDevice } from '../../../api/types'
import type { DeviceStatusSlice } from '../../../data/mockData'

const statusColors = {
    online: 'var(--ok)',
    anomalous: 'var(--watch)',
    offline: 'var(--text-muted)'
}

type DeviceStatusChartProps ={
    devices: ApiDevice[]
    loading: boolean
    error: string | null
}

function DeviceStatusChart({devices, loading, error}: DeviceStatusChartProps) {

    if(loading || error || devices.length === 0){
        let message = 'No devices found'
        if(loading){
            message = 'Loading devices...'
        }else if (error){
            message = `Couldn't load devices: ${error}`
        }

        return (
            <section className='statusChart'>
                <h2 className='statusChartTitle'>Device Status</h2>
                <p className={error ? 'statusChartError' : 'statusChartMessage'}>{message}</p>
            </section>
        )
    }

    const deviceStatus: DeviceStatusSlice[] = [
        { label: 'Online', count: devices.filter((d) => d.status === 'online').length, status: 'online' },
        { label: 'Anomalous', count: devices.filter((d) => d.status === 'anomalous').length, status: 'anomalous' },
        { label: 'Offline', count: devices.filter((d) => d.status === 'offline').length, status: 'offline' },
    ]
    const total = deviceStatus.reduce((sum,slice) => sum + slice.count, 0)
    const slices = deviceStatus.map((slice) => ({ ...slice, fill: statusColors[slice.status]}))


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
                {deviceStatus.map((slice) => (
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