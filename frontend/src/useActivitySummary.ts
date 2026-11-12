import {startLiveUpdates} from "./liveUpdates";
import {useEffect,useRef,useState} from "react";
import {getActivitySummary} from "./api/client";
import type {ApiActivitySummary,ApiDevice} from "./api/types";

export function useActivitySummary(device:ApiDevice|undefined,refresh=0){
 const id=device?.deviceId;
 const latest=useRef(device?.lastSeen);
 useEffect(()=>{latest.current=device?.lastSeen},[device?.lastSeen]);
 const [result,setResult]=useState<{key:string;data?:ApiActivitySummary;error?:string}>({key:""});
 const key=`${id}:${refresh}`;
 useEffect(()=>{
  if(!id)return;
  const controller=new AbortController();
  const stop=startLiveUpdates(async()=>{
   if(!latest.current)return;
   const end=new Date(new Date(latest.current).getTime()+1),start=new Date(end.getTime()-7*86400000);
   if(!Number.isFinite(end.getTime()))return;
   try {const data=await getActivitySummary(id,start.toISOString(),end.toISOString(),controller.signal);if(!controller.signal.aborted)setResult({key:`${id}:${refresh}`,data})}
   catch(e){if(!controller.signal.aborted)setResult(current=>({...current,key:`${id}:${refresh}`,error:e instanceof Error?e.message:"Activity summary unavailable"}))}
  },controller.signal);
  return ()=>{stop();controller.abort();};
 },[id,refresh]);
 return result.key===key?{...result,loading:false}:{data:undefined,error:undefined,loading:!!id};
}
