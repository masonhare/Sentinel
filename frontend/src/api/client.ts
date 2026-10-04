import type { ApiChange, ApiDevice, ApiError, HealthResponse } from './types'

async function getJson<T>(path: string): Promise<T> {
    const response = await fetch(path)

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