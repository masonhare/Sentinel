import type { Stat } from '../../../data/mockData'
import './StatCard.css'

function StatCard({ label, value, caption, status }: Stat) {

    return(
        <div className='statCard'>
            <div className='statCardHeader'>
                <span className='statCardLabel'>{label}</span>
                <span className={`statusDot ${status}`}></span>
            </div>
            <p className='statCardValue'>{value}</p>
            <p className='statCardCaption'>{caption}</p>
        </div>
    )

}

export default StatCard