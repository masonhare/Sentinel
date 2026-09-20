# Frontend API Contracts

This document identifies the initial data that the Project Sentinel frontend will need from the backend. These endpoints are proposals for team coordination and have not been implemented yet.

## General Format

- Responses should use JSON.
- Field names should use camelCase.
- Timestamps should use ISO 8601 UTC format.
- Traffic volume should be represented in bytes.

## Health Check

The frontend needs to display whether the Sentinel service is ready.

### Proposed Endpoint

`GET /api/health`

### Required Data

- `service`
- `ready`
- `message`
- `checked`

### Example Response

```json
{
  "service": "sentinel",
  "ready": true,
  "message": "listening on port 8080",
  "checked": "2026-09-20T21:45:00Z"
}
```

## Behavioral Changes

The frontend needs to display behavioral changes detected by Sentinel.

### Proposed Endpoints

- `GET /api/changes`
- `GET /api/changes/{changeId}`

### Required Data

- `id`
- `deviceId`
- `summary`
- `evidence`
- `risk`
- `status`
- `createdAt`
- `updatedAt`

### Supported Risk Values

- `low`
- `medium`
- `high`
- `critical`

### Supported Status Values

- `detected`
- `reviewing`
- `explained`
- `dismissed`

### Example Response

```json
{
  "id": "change-001",
  "deviceId": "device-001",
  "summary": "Traffic volume increased from its normal pattern.",
  "risk": "medium",
  "status": "detected",
  "createdAt": "2026-09-20T21:30:00Z",
  "updatedAt": "2026-09-20T21:30:00Z",
  "evidence": [
    {
      "deviceId": "device-001",
      "destination": "example.com",
      "protocol": "HTTPS",
      "bytes": 4500000,
      "connections": 25,
      "observedAt": "2026-09-20T21:25:00Z"
    }
  ]
}
```

## Observations

The frontend may need historical observations for traffic charts and supporting evidence.

### Proposed Endpoint

`GET /api/observations`

### Possible Filters

- `deviceId`
- `start`
- `end`
- `protocol`

### Required Data

- `deviceId`
- `destination`
- `protocol`
- `bytes`
- `connections`
- `observedAt`

## Future Contracts

The following contracts will be added after the backend defines the necessary models:

- Device inventory
- Device details
- Dashboard summary
- Behavioral baselines
- Aggregated traffic history

## Questions for the Backend Team

1. Will the first API expose observations directly?
2. Should behavioral changes support filtering by device, risk, and status?
3. Should list responses support pagination?
4. Will the frontend be allowed to change a behavioral change's status?
5. Should the health route be `/api/health` or `/health`?
6. When will device and baseline models be defined?
