import {useEffect,useState} from "react";
import {getActivitySummary} from "./api/client";
import type {ApiActivitySummary,ApiDevice} from "./api/types";

export function useActivitySummary(device:ApiDevice|undefined,refresh=0){
 const id=device?.deviceId, lastSeen=device?.lastSeen;
 const [result,setResult]=useState<{key:string;data?:ApiActivitySummary;error?:string}>({key:""});
 const key=`${id}:${lastSeen}:${refresh}`;
 useEffect(()=>{
  if(!id||!lastSeen)return;
  const controller=new AbortController();
  const end=new Date(new Date(lastSeen).getTime()+1),start=new Date(end.getTime()-7*86400000);
  if(!Number.isFinite(end.getTime()))return;
  getActivitySummary(id,start.toISOString(),end.toISOString(),controller.signal).then(data=>{if(!controller.signal.aborted)setResult({key:`${id}:${lastSeen}:${refresh}`,data})}).catch(e=>{if(!controller.signal.aborted)setResult({key:`${id}:${lastSeen}:${refresh}`,error:e instanceof Error?e.message:"Activity summary unavailable"})});
  return ()=>controller.abort();
 },[id,lastSeen,refresh]);
 return result.key===key?{...result,loading:false}:{data:undefined,error:undefined,loading:!!id};
}
