import { useEffect, useState } from 'react'
import { getChanges, getDevices } from '../../../api/client'
import type { ApiChange, ApiDevice } from '../../../api/types'
import { mockStats } from '../../../data/mockData'
import type { Stat } from '../../../data/mockData'
import ChangesFeed from '../ChangesFeed/ChangesFeed'
import StatCard from '../StatCard/StatCard'
import NetworkActivityChart from '../NetworkActivityChart/NetworkActivityChart'
import DeviceStatusChart from '../DeviceStatusChart/DeviceStatusChart'
import './DashboardPage.css'

function isToday(timestamp: string){
    return new Date(timestamp).toDateString() === new Date().toDateString()
}

function DashboardPage(){
    const [devices, setDevices] = useState<ApiDevice[]>([])
    const [changes, setChanges] = useState<ApiChange[]>([])
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState<string | null>(null)

    useEffect(() => {
        Promise.all([getDevices(), getChanges()])
            .then(([deviceData,changeData]) => {
                setDevices(deviceData)
                setChanges(changeData)
            })
            .catch((err: Error) => setError(err.message))
            .finally(() => setLoading(false))
    }, [])

    let liveStats: Stat[]
    if (loading || error){
        const caption = error ? "couldn't load live data" : 'Loading...'
        liveStats = [
            {label: 'Active Devices', value: '-', caption, status: 'info'},
            {label: 'Changes Detected Today', value: '-', caption, status: 'info'}
        ]
    }else{
        const onlineCount = devices.filter((d) => d.status === 'online').length
        const todaysChanges = changes.filter((c) => isToday(c.createdAt))
        const flaggedCount = todaysChanges.filter((c) => c.risk === 'high' || c.risk === 'critical').length

        liveStats =[
            {
                label: 'Active Devices',
                value: `${onlineCount} / ${devices.length}`,
                caption: `${devices.length} devices on the network`,
                status: 'ok',
            },
            {
                label: 'Changes Detected Today',
                value: String(todaysChanges.length),
                caption: `${flaggedCount} flagged as suspicious`,
                status: flaggedCount > 0 ? 'warning' : 'ok',
            },
        ]
    }

    const stats = [...liveStats, ...mockStats]

    return (
        <section className='dashboardPage'>
            <div className='statCardsRow'>
                {stats.map((stat) => (
                    <StatCard key={stat.label} {...stat}/>
                ))}
            </div>

            <div className='dashboardGrid'>
                <ChangesFeed/>
                <div className='dashboardSide'>
                    <NetworkActivityChart/>
                    <DeviceStatusChart devices={devices} loading={loading} error={error}/>
                </div>
            </div>
        </section>
    )
}

export default DashboardPage