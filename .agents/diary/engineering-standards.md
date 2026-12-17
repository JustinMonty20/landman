**Unrelated code smell.** The parcel publication log in `internal/connector/union/parceljob/shared.go` omits the available attempt ID. The trailing JSON error in `internal/vacancy/policy.go` uses `%v` for its cause. The standards comparison leaves existing application behavior unchanged.

**Scope tangent.** The existing Go security scanner also reads ignored Go files under installed UI dependencies and local verification artifacts. The new standards check selects Git source directories. The separate security scan still uses its existing policy.
