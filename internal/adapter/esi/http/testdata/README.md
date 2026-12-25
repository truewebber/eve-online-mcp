# ESI fixtures

Responses of CCP's ESI API, kept so the tests run offline. `source` in each file says where it came from: `recorded` is a response ESI gave, `openapi` is written from ESI's schema for an endpoint that needs a character token.

This is EVE Online game data. It belongs to CCP hf. and is not covered by this repository's MIT licence. It is here only to test this application.

To record again: `go test ./tests -run TestFixtures -update`.
