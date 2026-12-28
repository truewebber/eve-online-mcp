# ESI fixtures

Responses of CCP's ESI API, kept so the tests run offline. `source` in each file says where it came from: `recorded` is a response ESI gave, `written` is written by hand: what ESI tells only a signed-in character, told here about a pilot who does not exist, and the errors ESI cannot be made to give.

This is EVE Online game data. It belongs to CCP hf. and is not covered by this repository's MIT licence. It is here only to test this application.

To record again: `CONTACT=you@example.com go test ./tests -run TestFixtures -update`. The contact goes into the User-Agent, as CCP asks of every client; without it nothing is recorded.
