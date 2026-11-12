import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Alerts } from './pages';
import type { ApiChange, ApiDevice } from './api/types';
import { setViewNamespace } from './viewState';
afterEach(() => { cleanup(); setViewNamespace(); localStorage.clear(); });
it('selecting a preset clears contradictory risk and device filters', () => {
    const changes = [{ id: 'a', deviceId: 'laptop', risk: 'medium', status: 'detected', summary: 'Medium example', createdAt: '2026-11-10T00:00:00Z', updatedAt: '2026-11-10T00:00:00Z', evidence: [] }, { id: 'b', deviceId: 'workstation', risk: 'critical', status: 'reviewing', summary: 'Critical example', createdAt: '2026-11-10T00:00:00Z', updatedAt: '2026-11-10T00:00:00Z', evidence: [] }] as ApiChange[];
    const devices = [{ deviceId: 'laptop', name: 'Laptop' }, { deviceId: 'workstation', name: 'Workstation' }] as ApiDevice[];
    render(<Alerts devices={devices} changes={changes} search='' review={vi.fn()} onDevice={() => { }}/>);
    fireEvent.change(screen.getByLabelText('Finding risk'), { target: { value: 'medium' } });
    fireEvent.change(screen.getByLabelText('Finding device'), { target: { value: 'laptop' } });
    fireEvent.click(screen.getByRole('button', { name: 'High risk only' }));
    expect(screen.getByLabelText('Finding risk')).toHaveValue('all');
    expect(screen.getByLabelText('Finding device')).toHaveValue('');
    expect(screen.getByText('Critical example')).toBeInTheDocument();
    expect(screen.queryByText('Medium example')).not.toBeInTheDocument();
});
