import type { Change } from '../../../data/mockData'
import './ChangeCard.css'


function ChangeCard({change, deviceName}: {change: Change; deviceName: string}){
    const isCritical = change.risk === 'high' || change.risk === 'critical'
    const badgeLabel = isCritical ? 'CRITICAL' : 'WARNING'
    const badgeClass = isCritical ? 'critical' : 'warning'

    return (
        <div className='changeCard'>
            <div className='changeCardHeader'>
                <div className='changeCardTitleRow'>
                    <span className='changeCardDevice'>{deviceName}</span>
                    <span className={`changeBadge ${badgeClass}`}>{badgeLabel}</span>
                </div>
                <span className='changeCardTime'>{new Date(change.createdAt).toLocaleString()}</span>
            </div>
            <p className='changeCardTitle'>{change.title}</p>
            <p className='changeCardSummary'>{change.summary}</p>
        </div>
    )
}

export default ChangeCard