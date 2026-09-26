import './DevicesPage.css'

const devices = [
  { id: 'device-001', name: 'Office Laptop', ipAddress: '192.168.1.10', type: 'Laptop', status: 'Online', lastSeen: 'Sep 26, 2026' },
  { id: 'device-002', name: 'Office Printer', ipAddress: '192.168.1.20', type: 'Printer', status: 'Online', lastSeen: 'Sep 26, 2026' },
  { id: 'device-003', name: 'Unknown Device', ipAddress: '192.168.1.35', type: 'Unknown', status: 'Offline', lastSeen: 'Sep 26, 2026' },
]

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
            {devices.map((device) => (
              <tr key={device.id}>
                <td>{device.name}</td>
                <td>{device.ipAddress}</td>
                <td>{device.type}</td>
                <td>
                  <span
                    className={
                      device.status === 'Online'
                        ? 'deviceStatus online'
                        : 'deviceStatus offline'
                    }
                  >
                    {device.status}
                  </span>
                </td>
                <td>{device.lastSeen}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}

export default DevicesPage
