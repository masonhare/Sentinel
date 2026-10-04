import { LineChart, Line, XAxis, YAxis, ResponsiveContainer, Tooltip} from 'recharts'
import { mockActivity } from '../../../data/mockData'
import './NetworkActivityChart.css'

function NetworkActivityChart() {
    return(
        <section className='activityChart'>
            <div className='activityChartHeader'>
                <h2 className='activityChartTitle'>Network Activity (24h)</h2>
                <div className='activityChartLegend'>
                    <span className='legendItem actual'>Actual</span>
                    <span className='legendItem baseline'>Baseline</span>
                </div>
            </div>

            <ResponsiveContainer width="100%" height={180}>
                <LineChart data={mockActivity}>
                    <XAxis dataKey="time" stroke="var(--text-muted)" fontSize={11} tickLine={false} axisLine={false}/>
                    <YAxis hide/>
                    <Tooltip/>
                    <Line type="monotone" dataKey="actual" stroke="var(--watch)" strokeWidth={2} dot={false}/>
                    <Line type="monotone" dataKey="baseline" stroke="var(--text-muted)" strokeWidth={2} strokeDasharray="4 4" dot={false}/>
                </LineChart>
            </ResponsiveContainer>
        </section>
    )
}
export default NetworkActivityChart