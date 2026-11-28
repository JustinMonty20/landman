# Owner contact popup

- [Unrelated bug or code smell] Several existing browser tests require port 5174 as a literal value. Keep that port for this verification and defer the port configuration refactor. Use an isolated preview proxy that cannot reach the operator's API.
- [Unrelated bug] The unchanged future-time browser test failed once during the selected regressions. Its focused rerun and the later combined regression run passed. Do not change the task scheduler UI in this feature.
