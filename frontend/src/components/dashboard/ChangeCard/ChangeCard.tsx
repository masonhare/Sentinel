import './ChangeCard.css'
import type { ApiChange } from "../../../api/types"


function ChangeCard({change, deviceName}: {change: ApiChange; deviceName: string}){
    const isCritical = change.risk === 'high' || change.risk === 'critical'
    const badgeLabel = isCritical ? 'CRITICAL' : 'WARNING'
    const badgeClass = isCritical ? 'critical' : 'warning'

    //takes everything before ':' give title, takes everything after for the detail
    const colonIndex = change.summary.indexOf(': ')
    const title = colonIndex === -1 ? change.summary : change.summary.slice(0, colonIndex)
    const detail = colonIndex === -1 ? '' : change.summary.slice(colonIndex + 2)

    return (
        <div className='changeCard'>
            <div className='changeCardHeader'>
                <div className='changeCardTitleRow'>
                    <span className='changeCardDevice'>{deviceName}</span>
                    <span className={`changeBadge ${badgeClass}`}>{badgeLabel}</span>
                </div>
                <span className='changeCardTime'>{new Date(change.createdAt).toLocaleString()}</span>
            </div>
            <p className='changeCardTitle'>{title}</p>
            {detail && <p className='changeCardSummary'>{detail}</p>}
        </div>
    )
}

export default ChangeCard