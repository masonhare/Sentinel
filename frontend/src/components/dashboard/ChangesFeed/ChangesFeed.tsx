import { mockChanges, mockDevices } from '../../../data/mockData'
import ChangeCard from '../ChangeCard/ChangeCard'
import './ChangesFeed.css'

function ChangesFeed() {
    return (
        <section className='changesFeed'>
            <h2 className='changesFeedHeading'>Recent Significant Changes</h2>

            {mockChanges.length === 0 ? (
                <p className='changesFeedEmpty'>No recent changes</p>
            ) : (
                mockChanges.map((change) => {
                    const device = mockDevices.find((d) => d.id === change.deviceId)
                    return(
                        <ChangeCard 
                            key={change.id}
                            change={change}
                            deviceName={device ? device.name : 'Unknown device'}
                        />
                    )
                })
            )}
        </section>
    )
}

export default ChangesFeed