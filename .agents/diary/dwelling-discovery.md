**Unrelated test failure.** The county lock deadline test received a PostgreSQL socket timeout instead of `context.DeadlineExceeded` during concurrent checks. The discovery change does not modify the lock code. The command tests passed on a fresh disposable database.

**Unrelated test failure.** The tax source timeout test waited for the local HTTP handler until the Go test timeout. The test waits for a request with a 10 ms deadline. Repeat this check without concurrent browser tests.
