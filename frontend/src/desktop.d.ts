export {};
declare global {
 interface Window {
  sentinelDesktop?: {
   sessionChanged?:()=>Promise<void>;
   connect:()=>Promise<{workspace:string;running:boolean;error?:string}>;
   status:()=>Promise<{running:boolean;error?:string}>;
   stop:()=>Promise<{running:boolean;error?:string}>;
   guest:()=>Promise<{ok:boolean}>;
   signIn:()=>Promise<{online:boolean;message?:string}>;
   serverStatus?:()=>Promise<{online:boolean}>;
   copyInvitation?:(value:string)=>Promise<{ok:boolean}>;
  };
 }
}
