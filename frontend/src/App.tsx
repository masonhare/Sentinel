import './App.css'
import Sidebar from './components/Sidebar'
import { useState } from 'react'

function App(){
  const[activePage, setActivePage] = useState<string>('Overview')

  return(
    <div className="app">
      
      {/*sidebar component*/}
      <Sidebar activePage={activePage} setActivePage={setActivePage}></Sidebar>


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