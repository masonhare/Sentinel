import type { ApiChange, ApiDevice, ApiError, HealthResponse } from './types'

const TIMEOUT_MS = 10_000

async function getJson<T>(path: string): Promise<T> {
    let response: Response
    try{
        response = await fetch(path, {signal: AbortSignal.timeout(TIMEOUT_MS)})
    }catch(err){
        if(err instanceof DOMException && err.name=== 'TimeoutError'){
            throw new Error('The server took too long to respond', {cause:err})
        }
        throw new Error('Could not reach the server', {cause: err})
    }

    if(!response.ok){
        let message = `Request failed with status ${response.status}`
        try{
            const body = (await response.json()) as Partial<ApiError>
            if(body.error){
                message = body.error
            }
        } catch {
            //response not json; keep the default message
        }
        throw new Error(message)
    }

    return (await response.json()) as T
}

export function getHealth(){
    return getJson<HealthResponse>('/api/health')
}

export function getDevices(){
    return getJson<ApiDevice[]>('/api/devices')
}

export function getChanges() {
    return getJson<ApiChange[]>('/api/changes')
}

export function getChange(id: string){
    return getJson<ApiChange>(`/api/changes/${encodeURIComponent(id)}`)
}