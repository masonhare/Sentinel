import './DevicesPage.css'

import { mockDevices } from '../data/mockData'
import './DevicesPage.css'

function DevicesPage() {
  return (
    <section className="devicesPage">
      <h1>Devices</h1>
      <p className="devicesIntro">Devices observed on your network</p>

      <div className="devicesTableWrapper">
        <table className="devicesTable">
          <thead>
            <tr>
              <th>Device</th>
              <th>IP address</th>
              <th>Type</th>
              <th>Status</th>
              <th>Last seen</th>
            </tr>
          </thead>
          <tbody>
            {mockDevices.map((device) => (
              <tr key={device.id}>
                <td>{device.name}</td>
                <td>{device.ipAddress}</td>
                <td>{device.type}</td>
                <td>
                  <span className={`deviceStatus ${device.status}`}>
                    {device.status === 'online' ? 'Online' : 'Offline'}
                  </span>
                </td>
                <td>
                  {new Intl.DateTimeFormat('en-US', {
                    timeZone: 'UTC',
                    month: 'short',
                    day: 'numeric',
                    year: 'numeric',
                  }).format(new Date(device.lastSeen))}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}

export default DevicesPage
