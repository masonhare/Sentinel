
function Topbar(){
    return(
        <header className="topbar">
            <div className="leftSideBox">
                <p className="networkName">My Home Network</p>
                <div className="statusBar"><span id='bullet'>●</span>All Normal</div>
            </div>
            <div className="scanNetwork">Scan Network</div>
        </header>
    )
}
export default Topbar;