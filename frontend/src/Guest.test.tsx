import {act,cleanup,fireEvent,render,screen} from '@testing-library/react';
import {afterEach,expect,it,vi} from 'vitest';
import Guest from './Guest';
vi.mock('./App',()=>({default:({guest}:{guest:boolean})=><div>{guest?'Local network workspace':'Account workspace'}</div>}));
afterEach(()=>{cleanup();vi.useRealTimers();vi.unstubAllGlobals();});
it('shows loading immediately during sign-in and restores the existing guest view on failure',async()=>{
 let finish!:(value:{online:boolean})=>void;
 vi.stubGlobal('sentinelDesktop',{status:vi.fn().mockResolvedValue({running:true}),signIn:vi.fn(()=>new Promise(resolve=>{finish=resolve;}))});
 render(<Guest/>);fireEvent.click(screen.getByRole('button',{name:'Sign in'}));
 expect(screen.getByRole('heading',{name:'Connecting to Sentinel'})).toBeInTheDocument();
 expect(screen.getByText('Local network workspace')).toBeInTheDocument();
 await act(async()=>finish({online:false}));expect(screen.queryByRole('heading',{name:'Connecting to Sentinel'})).not.toBeInTheDocument();
 expect(screen.getByText('Local network workspace')).toBeInTheDocument();
});
it('detects a recovered server without leaving guest mode and offers sign-in',async()=>{
 vi.useFakeTimers();
 const serverStatus=vi.fn().mockResolvedValueOnce({online:false}).mockResolvedValueOnce({online:true}).mockResolvedValue({online:false});
 const signIn=vi.fn().mockResolvedValue({online:true});
 vi.stubGlobal('sentinelDesktop',{serverStatus,signIn,status:vi.fn().mockResolvedValue({running:true})});
 render(<Guest/>);await act(async()=>{});
 expect(screen.getByRole('alert')).toHaveTextContent('Server offline');
 await act(async()=>{await vi.advanceTimersByTimeAsync(10000);});
 expect(screen.getByRole('status')).toHaveTextContent('Server available');expect(screen.queryByRole('alert')).not.toBeInTheDocument();
 expect(screen.getByText('Local network workspace')).toBeInTheDocument();expect(signIn).not.toHaveBeenCalled();
 fireEvent.click(screen.getByRole('button',{name:'Sign in'}));await act(async()=>{});expect(signIn).toHaveBeenCalledTimes(1);
 await act(async()=>{await vi.advanceTimersByTimeAsync(10000);});expect(screen.getByRole('alert')).toHaveTextContent('Server offline');
 cleanup();const count=serverStatus.mock.calls.length;await act(async()=>{await vi.advanceTimersByTimeAsync(20000);});expect(serverStatus).toHaveBeenCalledTimes(count);
});
it('keeps local network access when sign-in cannot reach the shared server',async()=>{
 const signIn=vi.fn().mockResolvedValue({online:false,message:'Sentinel servers are unavailable. You can use guest mode.'});
 vi.stubGlobal('sentinelDesktop',{signIn,status:vi.fn().mockResolvedValue({running:true})});
 render(<Guest/>);expect(screen.getByText('Local network workspace')).toBeInTheDocument();
 expect(screen.getByText(/Sharing, reports & AI/)).toBeInTheDocument();fireEvent.click(screen.getByRole('button',{name:'Sign in'}));
 expect(await screen.findByRole('alert')).toHaveTextContent('Server offline');expect(screen.getByText('Local network workspace')).toBeInTheDocument();
 expect(screen.getByRole('button',{name:'Sign in'})).toBeEnabled();
 expect(screen.getByRole('dialog',{name:'Sign-in is currently unavailable'})).toHaveTextContent('your saved history is still available');
 fireEvent.click(screen.getByRole('button',{name:'Try again'}));
 await act(async()=>{});expect(signIn).toHaveBeenCalledTimes(2);
 fireEvent.click(screen.getByRole('button',{name:'Continue in guest mode'}));
 expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
 expect(screen.getByRole('button',{name:'Sign in'})).toHaveFocus();
 expect(screen.getByText('Local network workspace')).toBeInTheDocument();
});
it('updates the failed sign-in dialog when the server recovers and lets Escape dismiss it',async()=>{
 vi.useFakeTimers();
 const serverStatus=vi.fn().mockResolvedValueOnce({online:false}).mockResolvedValue({online:true});
 vi.stubGlobal('sentinelDesktop',{serverStatus,signIn:vi.fn().mockRejectedValue(new Error('offline')),status:vi.fn().mockResolvedValue({running:true})});
 render(<Guest/>);await act(async()=>{});
 fireEvent.click(screen.getByRole('button',{name:'Sign in'}));await act(async()=>{});
 expect(screen.getByRole('dialog',{name:'Sign-in is currently unavailable'})).toBeInTheDocument();
 await act(async()=>{await vi.advanceTimersByTimeAsync(10000);});
 const dialog=screen.getByRole('dialog',{name:'Sentinel is available'});
 expect(dialog).toHaveTextContent('The server is back online');
 fireEvent(dialog,new Event('cancel',{bubbles:true,cancelable:true}));
 expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
 expect(screen.getByText('Local network workspace')).toBeInTheDocument();
});
it('shows a capture warning while leaving saved guest history available',async()=>{
 vi.stubGlobal('sentinelDesktop',{status:vi.fn().mockResolvedValue({running:true,error:'Live capture is unavailable. Saved history remains available.'})});
 render(<Guest/>);expect(await screen.findByRole('status')).toHaveTextContent('Saved history remains available');expect(screen.getByText('Local network workspace')).toBeInTheDocument();
});

it('explains a demo server mismatch without switching the local network into simulation',async()=>{
 const message='This server is running a demo. Start the regular Sentinel server to sign in.';
 vi.stubGlobal('sentinelDesktop',{signIn:vi.fn().mockResolvedValue({online:false,message}),status:vi.fn().mockResolvedValue({running:true})});
 render(<Guest/>);fireEvent.click(screen.getByRole('button',{name:'Sign in'}));
 expect(await screen.findByRole('dialog')).toHaveTextContent(message);
 expect(screen.getByText('Local network workspace')).toBeInTheDocument();
});
