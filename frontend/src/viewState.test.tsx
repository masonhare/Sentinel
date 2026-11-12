import {afterEach,expect,it} from "vitest";
import {cleanup,fireEvent,render,screen} from "@testing-library/react";
import {setViewNamespace,useViewState} from "./viewState";
function Preferences(){const [value,setValue]=useViewState('alerts.false.preset','all');return <button onClick={()=>setValue('high')}>{value}</button>}
afterEach(()=>{cleanup();setViewNamespace();localStorage.clear()});
it('fresh demos do not inherit live or earlier demo filters; refresh preserves the same session',()=>{
 setViewNamespace();render(<Preferences/>);fireEvent.click(screen.getByRole('button'));cleanup();
 setViewNamespace('one');render(<Preferences/>);expect(screen.getByRole('button')).toHaveTextContent('all');fireEvent.click(screen.getByRole('button'));cleanup();
 setViewNamespace('two');render(<Preferences/>);expect(screen.getByRole('button')).toHaveTextContent('all');cleanup();
 setViewNamespace('one');render(<Preferences/>);expect(screen.getByRole('button')).toHaveTextContent('high');cleanup();
 setViewNamespace();render(<Preferences/>);expect(screen.getByRole('button')).toHaveTextContent('high');
});
