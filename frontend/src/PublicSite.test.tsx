import {cleanup,fireEvent,render,screen,waitFor} from '@testing-library/react';
import {afterEach,expect,it,vi} from 'vitest';
import PublicSite from './PublicSite';
afterEach(()=>{cleanup();vi.unstubAllGlobals();history.replaceState(null,'','/');});
const user={id:'it',name:'IT',email:'it@example.test'};
function mock(signedIn=false,invitationEmail=''){
 const fetcher=vi.fn(async(url:string,init?:RequestInit)=>{
  if(url==='/downloads/release.json')return new Response(JSON.stringify({available:true,size:140000000}));
  if(url.endsWith('/me'))return new Response(JSON.stringify(signedIn?{user,csrf:'csrf-token'}:{error:'Sign in'}),{status:signedIn?200:401});
  if(url.endsWith('/login')||url.endsWith('/register')){signedIn=true;return new Response(JSON.stringify({user,csrf:'csrf-token'}));}
  if(url.endsWith('/invitation-details'))return new Response(JSON.stringify({workspaceName:'Clinic',email:invitationEmail,expires:'2026-12-01T12:00:00Z'}));
  if(url.endsWith('/accept'))return new Response('{"ok":true}');
  throw new Error('Unexpected browser request: '+url+' '+init?.method);
 });vi.stubGlobal('fetch',fetcher);return fetcher;
}
it('shows only a Windows download page even when the URL contains a workspace',async()=>{
 history.replaceState(null,'','/?workspace=private-workspace');const fetcher=mock(true);render(<PublicSite/>);
 expect(await screen.findByRole('link',{name:/Download for Windows/})).toHaveAttribute('href','/downloads/windows');
 expect(screen.queryByText('Security & Network Dashboard')).not.toBeInTheDocument();
 expect(fetcher.mock.calls.every(([url])=>url==='/downloads/release.json')).toBe(true);
});
it('requires sign-in before showing invitation details and explicitly accepting',async()=>{
 history.replaceState(null,'','/?invite=private-token');const fetcher=mock();render(<PublicSite/>);
 await screen.findByRole('heading',{name:'Sign in to continue'});expect(location.search).not.toContain('private-token');expect(fetcher.mock.calls.some(([url])=>url.endsWith('/invitation-details'))).toBe(false);
 fireEvent.change(screen.getByLabelText('Email'),{target:{value:user.email}});fireEvent.change(screen.getByLabelText('Password'),{target:{value:'a-long-password'}});fireEvent.click(screen.getByRole('button',{name:'Sign in'}));
 await screen.findByRole('button',{name:'Accept invitation'});expect(screen.queryByRole('navigation',{name:'Main navigation'})).not.toBeInTheDocument();expect(fetcher.mock.calls.some(([url])=>url.endsWith('/accept'))).toBe(false);
 fireEvent.click(screen.getByRole('button',{name:'Accept invitation'}));await screen.findByText('Invitation accepted');
 const [,request]=fetcher.mock.calls.find(([url])=>url.endsWith('/accept'))!;expect(new Headers(request?.headers).get('X-Sentinel-CSRF')).toBe('csrf-token');expect(JSON.parse(request!.body as string)).toEqual({token:'private-token'});
 expect(screen.getByRole('link',{name:'Open Sentinel'})).toHaveAttribute('href',expect.stringContaining('sentinel://open?'));
 expect(fetcher.mock.calls.some(([url])=>url.includes('/workspaces')||url.includes('/devices')||url.includes('/learning'))).toBe(false);
});
it('keeps registration and invitation acceptance separate',async()=>{
 history.replaceState(null,'','/?invite=private-token');const fetcher=mock();render(<PublicSite/>);await screen.findByRole('heading',{name:'Sign in to continue'});fireEvent.click(screen.getByRole('button',{name:'Create an account'}));
 fireEvent.change(screen.getByLabelText('Your name'),{target:{value:'IT'}});fireEvent.change(screen.getByLabelText('Email'),{target:{value:user.email}});fireEvent.change(screen.getByLabelText('Password'),{target:{value:'long-password-123'}});fireEvent.click(screen.getByRole('button',{name:'Create account'}));
 await screen.findByRole('button',{name:'Accept invitation'});const [,request]=fetcher.mock.calls.find(([url])=>url.endsWith('/register'))!;expect(JSON.parse(request!.body as string)).not.toHaveProperty('invitation');expect(fetcher.mock.calls.some(([url])=>url.endsWith('/accept'))).toBe(false);
});
it('prevents accepting a named invitation under a different account',async()=>{
 history.replaceState(null,'','/?invite=private-token');mock(true,'someone-else@example.test');render(<PublicSite/>);expect(await screen.findByRole('button',{name:'Accept invitation'})).toBeDisabled();expect(screen.getByRole('alert')).toHaveTextContent('someone-else@example.test');
});
it('does not offer a broken download when no installer exists',async()=>{
 vi.stubGlobal('fetch',vi.fn().mockResolvedValue(new Response('{"available":false,"size":0}')));render(<PublicSite/>);expect(await screen.findByRole('button',{name:'Installer not available yet'})).toBeDisabled();expect(screen.queryByRole('link',{name:/Download for Windows/})).not.toBeInTheDocument();
});
it('never requests a workspace after a browser sign-in without an invitation',async()=>{
 history.replaceState(null,'','/?auth=signin');const fetcher=mock(true);render(<PublicSite/>);await waitFor(()=>expect(screen.getByRole('heading',{name:'You’re signed in'})).toBeInTheDocument());expect(fetcher.mock.calls.some(([url])=>url.endsWith('/workspaces'))).toBe(false);
});

it('shows versioned, grouped release notes and a matching Git tag link',async()=>{
 mock();render(<PublicSite/>);await screen.findByRole('link',{name:/Download for Windows/});
 expect(screen.getByRole('heading',{name:'Changelog'})).toBeInTheDocument();
 expect(screen.getByRole('heading',{name:'Bug fixes'})).toBeInTheDocument();
 expect(screen.getByRole('heading',{name:'Installation and setup'})).toBeInTheDocument();
 expect(screen.getByRole('link',{name:'View source for v0.1.0'})).toHaveAttribute('href','https://github.com/Andromeda-Skyline/Project-Sentinel/tree/0.1.0');
 expect(screen.getAllByText('v0.1.0')).toHaveLength(2);
 expect(screen.getByText('November 22, 2026',{selector:'time'})).toHaveAttribute('datetime','2026-11-22');
 expect(screen.getByText('Sentinel',{selector:'summary>span'}).closest('details')).toHaveAttribute('open');
});
