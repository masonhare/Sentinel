import './App.css'
import { useState } from 'react'

function App(){
  const[activePage, setActivePage] = useState<string>('Overview')

  return(
    <div className="app">
      
      {/*sidebar component*/}
      <aside className="sidebar">

        <div className='logoBox'>
          Sentinel
        </div>

        <div className='buttonBox'>
          <button className={activePage === 'Overview' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Overview')}>Overview</button>
          <button className={activePage === 'Devices' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Devices')}>Devices</button>
          <button className={activePage === 'Activity' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Activity')}>Activity</button>
          <button className={activePage === 'Setup' ? 'navButton active' : 'navButton'} onClick={() => setActivePage('Setup')}>Setup</button>
        </div>

        <div className='accountBox'>
          <div className='profilePhoto'></div>
          <div className='accountInfo'>
            <p className='accountName'>Jane Doe</p>
            <p className='accountEmail'>janedoe@gmail.com</p>
          </div>
        </div>

      </aside>


      {/*main component*/}
      <div className="main">

        {/*topbar component*/}
        <header className="topbar">
          <div className='leftSideBox'>
            <p className='networkName'>My Home Network</p>
            <div className='statusBar'><span id='bullet'>●</span>All Normal</div>
          </div>
          <div className='scanNetwork'>Scan Nework</div>
        </header>

        {/*main content area component*/}
        <div className="content">
          Main content goes here
        </div>
      </div>



    </div>
  )
}

export default App 