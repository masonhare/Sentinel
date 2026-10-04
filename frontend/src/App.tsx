import './App.css'
import Sidebar from './components/Sidebar'
import Topbar from './components/Topbar'
import { useState } from 'react'
import DevicesPage from './components/DevicesPage'


import StatCard from './components/dashboard/StatCard/StatCard'
import {mockStats} from './data/mockData'

function App(){
  const[activePage, setActivePage] = useState<string>('Overview')

  return(
    <div className="app">
      
      {/*sidebar component*/}
      <Sidebar activePage={activePage} setActivePage={setActivePage}/>


      {/*main component*/}
      <div className="main">

        <Topbar></Topbar>


        {/*main content area component*/}
        <div className="content">
          {activePage === 'Devices' ? (
            <DevicesPage />
          ) : (
            mockStats.map((stat) => (
              <StatCard key={stat.label} {...stat}/>
            ))
          )}
        </div>

        
      </div>



    </div>
  )
}

export default App 
