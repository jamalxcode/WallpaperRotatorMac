package main

// Windows has no IANA time zone files, so the world clocks and the US market
// hours need Go's copy built in (about 450 KB).
import _ "time/tzdata"
