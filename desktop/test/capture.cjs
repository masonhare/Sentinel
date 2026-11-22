// Chromium can retire a compositor surface during same-window navigation.
// Retry transient capture failures after the next frame; persistent failures still fail the check.
module.exports=async function capture(win){
 for(let attempt=0;attempt<4;attempt++){
  try{return await win.webContents.capturePage();}
  catch(error){if(attempt===3)throw error;await new Promise(resolve=>setTimeout(resolve,250));}
 }
};
