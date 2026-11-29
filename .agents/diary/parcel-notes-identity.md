# Parcel notes identity

- [Out-of-scope decision] A worktree request was mistaken for permission to change the running preview. The prior preview was restored. After an explicit runtime instruction, the original main checkout was updated and used for the API and UI. Keep future code-worktree requests separate from runtime changes.
- [Unrelated bug] The existing Vite bundle-size warning remains. Dependency and bundle changes are outside this notes fix.
