import { mockStats } from '../../../data/mockData'
import ChangesFeed from '../ChangesFeed/ChangesFeed'
import StatCard from '../StatCard/StatCard'
import './DashboardPage.css'

function DashboardPage() {    return(
        <section className='dashboardPage'>
            <div className='statCardsRow'>
                {mockStats.map((stat) => (
                    <StatCard key={stat.label} {...stat}/>
                ))}
            </div>
            <ChangesFeed/>
        </section>
    )
}

export default DashboardPage