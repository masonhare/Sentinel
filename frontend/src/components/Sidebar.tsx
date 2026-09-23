

function Sidebar({activePage, setActivePage}:{
    activePage: string
    setActivePage: (page: string) => void
}) {
    return(
        <aside className="sidebar">

        {/*Top of the sidebar, contains the logo */}
        <div className='logoBox'>
          Sentinel
        </div>


        {/* Nav buttons*/}
        <div className='buttonBox'>
          <button className={activePage === 'Overview' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Overview')}>Overview</button>
          <button className={activePage === 'Devices' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Devices')}>Devices</button>
          <button className={activePage === 'Activity' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Activity')}>Activity</button>
          <button className={activePage === 'Setup' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Setup')}>Setup</button>
        </div>

        {/* The end of the sidebar */}
        <div className='accountBox'>
          <div className='profilePhoto'></div>
          <div className='accountInfo'>
            <p className='accountName'>Jane Doe</p>
            <p className='accountEmail'>janedoe@gmail.com</p>
          </div>
        </div>

      </aside>

    )
}

export default Sidebar