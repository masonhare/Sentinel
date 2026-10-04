import { mockStats } from '../../../data/mockData'
import ChangesFeed from '../ChangesFeed/ChangesFeed'
import StatCard from '../StatCard/StatCard'
import './DashboardPage.css'
import NetworkActivityChart from '../NetworkActivityChart/NetworkActivityChart'

function DashboardPage() {    return(
        <section className='dashboardPage'>
            <div className='statCardsRow'>
                {mockStats.map((stat) => (
                    <StatCard key={stat.label} {...stat}/>
                ))}
            </div>
            <ChangesFeed/>
            <NetworkActivityChart/>
        </section>
    )
}

export default DashboardPage