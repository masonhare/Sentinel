import { useEffect, useState } from 'react'
import { getChanges } from '../../../api/client'
import type { ApiChange } from '../../../api/types'
import ChangeCard from '../ChangeCard/ChangeCard'
import './ChangesFeed.css'

function ChangesFeed(){
    const [changes, setChanges] = useState <ApiChange[]>([])
    const [loading, setLoading] = useState(true)
    const [error, setError] = useState<string | null>(null)

    useEffect(() => {
        getChanges()
            .then((data) => setChanges(data))
            .catch((err: Error) => setError(err.message))
            .finally(() => setLoading(false))
    }, [])

    let content
    if(loading) {
        content = <p className='changesFeedEmpty'>Loading changes...</p>
    } else if(error) {
        content = <p className='changesFeedError'>Couldn't load changes: {error}</p>
    } else if(changes.length === 0){
        content= <p className='changesFeedEmpty'>No recent changes</p>
    } else{
        content = changes.map((change) => (
            <ChangeCard key={change.id} change={change} deviceName={change.deviceId}/>
        ))
    }

    return(
        <section className='changesFeed'>
            <h2 className='changesFeedHeading'>Recent Significant Changes</h2>
            {content}
        </section>
    )
}

export default ChangesFeed