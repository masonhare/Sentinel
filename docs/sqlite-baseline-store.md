# SQLite baseline store (W2-08)

`store.OpenSQLiteBaselineStore(ctx, path)` creates or opens a local database and
initializes the `baseline_snapshots` table. Its parent directory must already
exist. Call `Close()` when done. `:memory:` is supported for disposable tests.

```go
baselineStore, err := store.OpenSQLiteBaselineStore(ctx, "sentinel.db")
if err != nil {
    return err
}
defer baselineStore.Close()

if err := baselineStore.Save(ctx, snapshot); err != nil {
    return err
}
current, err := baselineStore.GetCurrent(ctx, snapshot.DeviceID)
```

The store implements `core.BaselineStore` and follows the W2-07 contract. Each
device ID is a primary key. A parameterized SQLite upsert atomically replaces its
current snapshot, even if the new snapshot has an older BuiltAt timestamp.
Invalid snapshots are rejected before writing. JSON encoding and decoding prevent
shared destination/activity slices. Invalid stored data is reported as an error,
not as an absent device.

## Storage and dependencies

- Driver: `modernc.org/sqlite`, pinned in `go.mod`; dependency checksums are in
  `go.sum`. This pure-Go driver does not require a C compiler.
- Table: `baseline_snapshots(device_id, format_version, snapshot_json)`.
- Format version 1 stores the complete snapshot as JSON, preserving timestamp
  precision, duration values, ranges and lists. The indexed device key supports
  the current lookup contract; querying individual snapshot attributes is not
  part of this task. Schema/data format changes will need explicit migration.
- One retained connection serializes this store's writes and supports in-memory
  databases. A five-second busy timeout allows contention with other connections
  before reporting an error. Contexts are passed to database operations.
- Other tables are untouched, so future observation storage can share the file.
  Driver and connection conventions should be coordinated when W2-03 is added.

Run `go test ./internal/store -run TestSQLiteBaseline -v` to verify persistence
after reopening, replacement, independent data, invalid input, cancellation,
concurrent calls, and storage failures. Tests use temporary databases.

Application startup does not open a database yet; integration remains W2-12.
Driver documentation: https://pkg.go.dev/modernc.org/sqlite
