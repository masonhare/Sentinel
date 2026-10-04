import './App.css'
import Sidebar from './components/Sidebar'
import Topbar from './components/Topbar'
import { useState } from 'react'
import DevicesPage from './components/DevicesPage'
import DashboardPage from './components/dashboard/DashboardPage/DashboardPage'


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
          {activePage === 'Devices' ? <DevicesPage/> : <DashboardPage/>}
        </div>

        
      </div>



    </div>
  )
}

export default App 
