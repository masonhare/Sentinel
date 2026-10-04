import { mockStats } from '../../../data/mockData'
import ChangesFeed from '../ChangesFeed/ChangesFeed'
import StatCard from '../StatCard/StatCard'
import './DashboardPage.css'
import NetworkActivityChart from '../NetworkActivityChart/NetworkActivityChart'
import DeviceStatusChart from '../DeviceStatusChart/DeviceStatusChart'

function DashboardPage() {    
    return(
        <section className='dashboardPage'>
            <div className='statCardsRow'>
                {mockStats.map((stat) => (
                    <StatCard key={stat.label} {...stat}/>
                ))}
            </div>

            <div className='dashboardGrid'>
                <ChangesFeed/>

                <div className='dashboardSide'>
                    <NetworkActivityChart/>
                    <DeviceStatusChart/>
                </div>
            </div>
        </section>
    )
}

export default DashboardPage